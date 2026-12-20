package main

import (
	"encoding/binary"
	"os"
	"sort"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestFixtureDate(t *testing.T) {
	if fixtureDate(0x07ea4af8) != "2026-09-05" || fixtureDate(2027<<16|366) != "" || fixtureDate(2028<<16|366) != "2028-12-31" {
		t.Fatal("invalid packed fixture date")
	}
}

func TestValidateTraining(t *testing.T) {
	date := "2026-09-06"
	old := [3]uint16{301, 303, 200}
	days := map[string][3]uint16{date: old}
	change := TrainingChange{Date: date, From: old[:], To: []uint16{300, 300, 300}}
	plan := TrainingPlan{Today: "2026-09-05", End: "2027-05-30", Changes: []TrainingChange{change}}
	if err := validateTraining(&plan, days); err != nil {
		t.Fatal(err)
	}
	check := func() {
		t.Helper()
		if validateTraining(&plan, days) == nil {
			t.Fatal("unsafe edit accepted")
		}
	}
	plan.Dates = []string{date}
	check()
	plan.Dates = nil
	plan.Today = date
	check()
	plan.Today = "2026-09-05"
	days[date] = [3]uint16{301, 303, 300}
	check()
	travel := [3]uint16{402, 300, 300}
	days[date] = travel
	plan.Changes[0].From = travel[:]
	check()
}

func TestTrainingSeasonBoundary(t *testing.T) {
	date := "2027-05-30"
	old := [3]uint16{301, 300, 300}
	days := map[string][3]uint16{date: old}
	plan := TrainingPlan{Today: "2026-09-05", End: date, Changes: []TrainingChange{
		{Date: date, From: old[:], To: []uint16{300, 300, 300}},
	}}
	if err := validateTraining(&plan, days); err != nil {
		t.Fatal(err)
	}
	for _, end := range []string{"2027-05-29", "2027-09-07", ""} {
		plan.End = end
		if validateTraining(&plan, days) == nil {
			t.Errorf("accepted invalid end %s", end)
		}
	}
}

func TestTrainingServicePacket(t *testing.T) {
	plan := &TrainingPlan{Team: 2000778733, Today: "2026-09-05"}
	date, _ := time.Parse(time.DateOnly, "2026-09-06")
	expected := [3]uint16{301, 101, 300}
	for _, cmd := range []byte{9, 10} {
		buf, err := trainingPacket(cmd, 42, 0x18007790, 0x1017ee8, date, 1, expected, 300, plan)
		if err != nil || len(buf) != 32 || buf[0] != cmd || buf[15] != 1 ||
			binary.LittleEndian.Uint32(buf[20:]) != plan.Team ||
			binary.LittleEndian.Uint16(buf[13:]) != binary.LittleEndian.Uint16(buf[24:])+1 ||
			binary.LittleEndian.Uint16(buf[16:]) != expected[1] || binary.LittleEndian.Uint16(buf[18:]) != 300 {
			t.Fatalf("invalid training packet %x: %v", buf, err)
		}
		for i, old := range expected {
			if binary.LittleEndian.Uint16(buf[26+2*i:]) != old {
				t.Fatal("missing previous session")
			}
		}
	}
	if _, err := trainingPacket(4, 42, 0, 0, date, 0, expected, 300, plan); err == nil {
		t.Fatal("legacy edit command accepted")
	}
}

// Opt-in only. Request missing weeks and independently reread FM without submitting edits.
func TestLiveTrainingBackground(t *testing.T) {
	if os.Getenv("FM_LIVE_TRAINING_CHECK") != "1" {
		t.Skip("requires a paused FM career and the channel probe plugin")
	}
	data, err := readTraining(nil)
	if err != nil {
		t.Fatal(err)
	}
	today := data["today"].(string)
	start, err := time.Parse(time.DateOnly, today)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range data["teams"].([]object) {
		dates := row["dates"].([]string)
		seasonEnd := time.Date(start.Year(), time.May, 31, 0, 0, 0, 0, time.UTC)
		if start.Month() >= time.June {
			seasonEnd = time.Date(start.Year()+1, time.May, 31, 0, 0, 0, 0, time.UTC)
		}
		for _, date := range dates {
			fixture, err := time.Parse(time.DateOnly, date)
			if err == nil && !fixture.Before(start) && fixture.Before(start.AddDate(0, 0, 366)) && fixture.After(seasonEnd) {
				seasonEnd = fixture
			}
		}
		plan := TrainingPlan{Team: row["id"].(uint32), Today: today, End: seasonEnd.Format(time.DateOnly), Dates: dates, probeOnly: true}
		if os.Getenv("FM_TRAINING_PROBE") == "1" {
			if _, err := readTraining(&plan); err != nil {
				t.Errorf("team %d binding: %v", plan.Team, err)
			} else {
				t.Logf("team %d binding confirmed", plan.Team)
			}
		}
		plan.probeOnly = false
		if _, err := readTraining(&plan); err != nil {
			t.Errorf("team %d weeks: %v", plan.Team, err)
			continue
		}
		check, err := readTraining(nil)
		if err != nil {
			t.Fatal(err)
		}
		var days map[string][3]uint16
		for _, team := range check["teams"].([]object) {
			if team["id"] == plan.Team {
				days = team["days"].(map[string][3]uint16)
			}
		}
		for key, slots := range row["days"].(map[string][3]uint16) {
			if got, found := days[key]; !found || got != slots {
				t.Fatalf("team %d: existing sessions changed on %s during week loading", plan.Team, key)
			}
		}
		for d := start.AddDate(0, 0, 1); d.Format(time.DateOnly) <= plan.End; d = d.AddDate(0, 0, 1) {
			if _, ok := days[d.Format(time.DateOnly)]; !ok {
				t.Fatalf("team %d missing %s", plan.Team, d.Format(time.DateOnly))
			}
		}
		t.Logf("team %d calendar verified through %s", plan.Team, plan.End)
	}
}

func TestLiveTrainingWeekLookup(t *testing.T) {
	if os.Getenv("FM_WEEK_LOOKUP") != "1" {
		t.Skip("requires paused FM and an open career")
	}
	window, err := fmWindow()
	if err != nil {
		t.Fatal(err)
	}
	var pid uint32
	windows.GetWindowThreadProcessId(window, &pid)
	base, err := fixtureBase(pid)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.OpenProcess(windows.PROCESS_VM_READ|windows.PROCESS_QUERY_INFORMATION, false, pid)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(h)
	r := fixtureReader{h, base}
	club := r.club()
	begin, end := r.ptr(club+24), r.ptr(club+32)
	if club == 0 || begin == 0 || end <= begin || end-begin > 32*8 {
		t.Fatal("missing club")
	}
	today, err := time.Parse(time.DateOnly, fixtureDate(uint32(r.ptr(base+0x5884560))))
	if err != nil {
		t.Fatal(err)
	}
	for p := begin; p < end; p += 8 {
		team := r.ptr(p)
		if r.ptr(team) != base+0x4e9e6b8 || r.ptr(team+48) != club {
			t.Fatal("team mismatch")
		}
		id, manager := r.calendarIDs(team)
		days := r.trainingDays(team)
		t.Logf("uid=%d id=%#x manager=%#x days=%d", uint32(r.ptr(team+12)), id, manager, len(days))
		date := today.AddDate(0, 2, 0)
		if os.Getenv("FM_WEEK_EXISTING") != "1" && len(days) > 0 {
			last := ""
			for day := range days {
				if day > last {
					last = day
				}
			}
			lastDate, parseErr := time.Parse(time.DateOnly, last)
			if parseErr != nil {
				t.Fatal(parseErr)
			}
			date = lastDate.AddDate(0, 0, 7)
		}
		before, editing := r.trainingSnapshot(team)
		if editing || len(days) == 0 {
			continue
		}
		if os.Getenv("FM_WEEK_EXISTING") == "1" {
			date = today.AddDate(0, 0, 5+7*int((p-begin)/8))
		}
		plan := TrainingPlan{Team: uint32(r.ptr(team + 12)), Today: today.Format(time.DateOnly)}
		if err := sendTraining(10, pid, id, manager, date, 0, [3]uint16{}, 300, &plan); err != nil {
			t.Fatal(err)
		}
		time.Sleep(500 * time.Millisecond)
		after := r.trainingDays(team)
		week, open := r.trainingSnapshot(team)
		t.Logf("snapshot %s -> %s, open=%v", before, week, open)
		if open || week != before {
			t.Errorf("loading a week changed the FM edit state")
		}
		for key, slots := range days {
			if got, found := after[key]; !found || got != slots {
				t.Fatalf("loading a week changed %s for team %d", key, plan.Team)
			}
		}
		if _, ok := after[date.Format(time.DateOnly)]; !ok {
			t.Errorf("missing %s after request; days=%d", date.Format(time.DateOnly), len(after))
		}
	}
}

func TestLiveTrainingFixtures(t *testing.T) {
	if os.Getenv("FM_LIVE_FIXTURES") != "1" {
		t.Skip("requires a paused FM career")
	}
	data, err := new(App).TrainingFixtures()
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range data["teams"].([]object) {
		days := row["days"].(map[string][3]uint16)
		if len(days) == 0 {
			t.Errorf("missing calendar for team %v", row["id"])
		}
		dates := make([]string, 0, len(days))
		for date := range days {
			dates = append(dates, date)
		}
		sort.Strings(dates)
		t.Log(row["id"], len(days), dates[0], dates[len(dates)-1], days["2026-09-06"], days["2026-10-01"], days["2026-10-15"])
	}
}
