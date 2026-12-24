package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sort"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Only the verified FM 27.2.1 build has these team and fixture layouts.
type fixtureReader struct {
	process windows.Handle
	base    uintptr
}

func (r fixtureReader) ptr(addr uintptr) uintptr {
	var v uintptr
	if windows.ReadProcessMemory(r.process, addr, (*byte)(unsafe.Pointer(&v)), 8, nil) != nil {
		return 0
	}
	return v
}

func fixtureBase(pid uint32) (uintptr, error) {
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPMODULE, pid)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(s)
	var mod windows.ModuleEntry32
	mod.Size = uint32(unsafe.Sizeof(mod))
	for err = windows.Module32First(s, &mod); err == nil; err = windows.Module32Next(s, &mod) {
		if strings.EqualFold(windows.UTF16ToString(mod.Module[:]), "game_plugin.dll") &&
			matchesFile(windows.UTF16ToString(mod.ExePath[:]), game2721) {
			return mod.ModBaseAddr, nil
		}
	}
	return 0, errors.New("requires FM 27.2.1 with a loaded career")
}

// Resolve the human manager's team through the selection tree. Reject ambiguous saves.
func (r fixtureReader) club() uintptr {
	list := r.ptr(r.base + 0x58cd8d0)
	first := r.ptr(list + 32)
	if first == 0 || r.ptr(list+40) != first+8 {
		return 0
	}
	manager := r.ptr(first)
	owner := r.ptr(manager + 0x78)
	if r.ptr(owner) != r.base+0x4e7cf7c {
		return 0
	}
	table := r.ptr(r.ptr(r.base+0x58d9660) + 128)
	start, end := r.ptr(table), r.ptr(table+8)
	if start == 0 || end-start > 8*5000000 {
		return 0
	}
	stack := []uintptr{r.ptr(r.ptr(manager) + 8)}
	var club uintptr
	for count := 0; len(stack) > 0 && count < 128; count++ {
		node := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if node == 0 || byte(r.ptr(node+25)) != 0 {
			continue
		}
		stack = append(stack, r.ptr(node), r.ptr(node+16))
		id := r.ptr(node+32) & 0xffffffff
		if id >= (end-start)/8 {
			continue
		}
		team := r.ptr(start + id*8)
		if r.ptr(team) != r.base+0x4e9e6b8 || r.ptr(team+128) != owner || byte(r.ptr(team+40)) != 0 {
			continue
		}
		if club != 0 && club != r.ptr(team+48) {
			return 0
		}
		club = r.ptr(team + 48)
	}
	if len(stack) > 0 {
		return 0
	}
	return club
}

func fixtureDate(raw uint32) string {
	year, day := int(raw>>16), int(raw&511)
	if year < 1900 || year > 2100 || day < 1 || day > 366 {
		return ""
	}
	date := time.Date(year, 1, day, 0, 0, 0, 0, time.UTC)
	if date.Year() != year {
		return ""
	}
	return date.Format(time.DateOnly)
}

// FM's training manager indexes calendars by the human person and team.
// Week +0x0c is Monday; each day has two flag bytes and three session IDs.
func (r fixtureReader) trainingDays(team uintptr) map[string][3]uint16 {
	owner := r.ptr(r.ptr(r.ptr(r.ptr(r.base+0x58cd8d0)+32)) + 0x78)
	service := r.ptr(r.base + 0x58ca090)
	begin, end := r.ptr(service+64), r.ptr(service+72)
	if owner == 0 || begin == 0 || end-begin > 8*128 {
		return nil
	}
	for p := begin; p < end; p += 8 {
		manager := r.ptr(p)
		if r.ptr(manager+144) != owner+0x440 {
			continue
		}
		node := r.ptr(r.ptr(manager+64) + 8)
		for depth := 0; node != 0 && depth < 32 && byte(r.ptr(node+25)) == 0; depth++ {
			key := r.ptr(node + 32)
			if team < key {
				node = r.ptr(node)
				continue
			}
			if team > key {
				node = r.ptr(node + 16)
				continue
			}
			first, last := r.ptr(node+72), r.ptr(node+80)
			if first == 0 || last-first > 8*128 || (last-first)%8 != 0 {
				return nil
			}
			days := map[string][3]uint16{}
			for w := first; w < last; w += 8 {
				week := r.ptr(w)
				var buf [60]byte
				if week == 0 || windows.ReadProcessMemory(r.process, week+12, &buf[0], 60, nil) != nil {
					return nil
				}
				monday, err := time.Parse(time.DateOnly, fixtureDate(binary.LittleEndian.Uint32(buf[:])))
				if err != nil || monday.Weekday() != time.Monday {
					return nil
				}
				for i := 0; i < 7; i++ {
					var slots [3]uint16
					for j := range slots {
						slots[j] = binary.LittleEndian.Uint16(buf[6+i*8+j*2:])
					}
					date := monday.AddDate(0, 0, i).Format(time.DateOnly)
					if _, duplicate := days[date]; duplicate {
						return nil
					}
					days[date] = slots
				}
			}
			if first != r.ptr(node+72) || last != r.ptr(node+80) {
				return nil
			}
			return days
		}
	}
	return nil
}

// FIXTURE and FIXTURE_RESULT share home, away and date fields. FM also keeps
// copies of fixtures for its UI, so coalesce dates within each team only.
func (r fixtureReader) scan(teams map[uintptr]map[string]bool) {
	const chunk = 1 << 20
	buf := make([]byte, chunk+80)
	var region windows.MemoryBasicInformation
	for addr := uintptr(0); windows.VirtualQueryEx(r.process, addr, &region, unsafe.Sizeof(region)) == nil; {
		end := region.BaseAddress + region.RegionSize
		if end <= addr {
			break
		}
		addr = end
		if region.State != windows.MEM_COMMIT || region.Type != 0x20000 || region.Protect != windows.PAGE_READWRITE {
			continue
		}
		for p := region.BaseAddress; p < end; p += chunk {
			n := min(uintptr(len(buf)), end-p)
			if n < 80 || windows.ReadProcessMemory(r.process, p, &buf[0], n, nil) != nil {
				continue
			}
			for i := 0; i+80 <= int(n) && i < chunk; i += 8 {
				vt := uintptr(binary.LittleEndian.Uint64(buf[i:])) - r.base
				if vt != 0x4e72f18 && vt != 0x4cb4058 {
					continue
				}
				for _, off := range []int{8, 16} {
					team := uintptr(binary.LittleEndian.Uint64(buf[i+off:]))
					if dates := teams[team]; dates != nil {
						if d := fixtureDate(binary.LittleEndian.Uint32(buf[i+76:])); d != "" {
							dates[d] = true
						}
					}
				}
			}
		}
	}
}

func (a *App) TrainingFixtures() (object, error) {
	return readTraining(nil)
}

type TrainingPlan struct {
	probeOnly bool
	Team      uint32           `json:"team"`
	Today     string           `json:"today"`
	End       string           `json:"end"`
	Dates     []string         `json:"dates"`
	Changes   []TrainingChange `json:"changes"`
}

type TrainingChange struct {
	Date string   `json:"date"`
	From []uint16 `json:"from"`
	To   []uint16 `json:"to"`
}

func (a *App) ApplyTraining(plan TrainingPlan) (object, error) {
	if !a.scan.TryLock() {
		return nil, errors.New("another FM operation is running")
	}
	defer a.scan.Unlock()
	if plan.Team == 0 || len(plan.Changes) > 366 {
		return nil, errors.New("invalid training plan")
	}
	return readTraining(&plan)
}

func readTraining(plan *TrainingPlan) (object, error) {
	window, err := fmWindow()
	if err != nil {
		return nil, err
	}
	var pid uint32
	windows.GetWindowThreadProcessId(window, &pid)
	base, err := fixtureBase(pid)
	if err != nil {
		return nil, err
	}
	h, err := windows.OpenProcess(windows.PROCESS_VM_READ|windows.PROCESS_QUERY_INFORMATION, false, pid)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	r := fixtureReader{h, base}
	club := r.club()
	begin, end := r.ptr(club+24), r.ptr(club+32)
	if club == 0 || begin == 0 || end <= begin || end-begin > 32*8 || (end-begin)%8 != 0 {
		return nil, errors.New("could not identify a single managed club")
	}
	today := fixtureDate(uint32(r.ptr(base + 0x5884560)))
	if today == "" {
		return nil, errors.New("FM date unavailable")
	}
	teams := map[uintptr]map[string]bool{}
	for p := begin; p < end; p += 8 {
		t := r.ptr(p)
		if r.ptr(t) == base+0x4e9e6b8 && r.ptr(t+48) == club {
			teams[t] = map[string]bool{}
		}
	}
	r.scan(teams)
	if club != r.club() || today != fixtureDate(uint32(r.ptr(base+0x5884560))) {
		return nil, errors.New("career changed while reading fixtures; retry when paused")
	}
	rows := []object{}
	for p := begin; p < end; p += 8 {
		t := r.ptr(p)
		if teams[t] == nil || r.ptr(t+48) != club {
			return nil, errors.New("team list changed or unavailable")
		}
		dates := []string{}
		days := r.trainingDays(t)
		for date, slots := range days {
			for _, slot := range slots {
				if slot == 500 {
					teams[t][date] = true
				}
			}
		}
		for d := range teams[t] {
			dates = append(dates, d)
		}
		sort.Strings(dates)
		if plan != nil && uint32(r.ptr(t+12)) == plan.Team {
			if today != plan.Today || !slices.Equal(dates, plan.Dates) {
				return nil, errors.New("fixtures changed; refresh before applying")
			}
			if err := validateTraining(plan, days); err != nil {
				return nil, err
			}
			if plan.probeOnly {
				teamID, managerID := r.calendarIDs(t)
				return nil, sendTraining(6, pid, teamID, managerID, time.Unix(0, 0), 0, [3]uint16{}, 300, plan)
			}
			if len(plan.Changes) == 0 {
				return r.prepareWeeks(pid, t, club, plan, days)
			}
			return r.applyTraining(pid, t, club, plan)
		}
		kind := int(byte(r.ptr(t + 40)))
		rows = append(rows, object{"id": uint32(r.ptr(t + 12)), "kind": kind, "group": teamGroup(kind), "dates": dates, "days": days})
	}
	if plan != nil {
		return nil, errors.New("team unavailable; refresh fixtures")
	}
	return object{"today": today, "teams": rows}, nil
}

func validateTraining(plan *TrainingPlan, days map[string][3]uint16) error {
	today, err := time.Parse(time.DateOnly, plan.Today)
	if err != nil {
		return err
	}
	end, err := time.Parse(time.DateOnly, plan.End)
	if err != nil || !end.After(today) || end.After(today.AddDate(0, 0, 366)) || end.Unix()/86400 > 65535 {
		return errors.New("select an end date within the next 366 days")
	}
	prev := plan.Today
	for _, change := range plan.Changes {
		d, err := time.Parse(time.DateOnly, change.Date)
		current, ok := days[change.Date]
		if err != nil || change.Date <= prev || d.After(end) || !ok ||
			!slices.Equal(change.From, current[:]) || len(change.To) != 3 || slices.Contains(plan.Dates, change.Date) {
			return fmt.Errorf("calendar changed or unavailable on %s; refresh fixtures", change.Date)
		}
		for i, id := range change.To {
			if current[i] > 304 || !slices.Contains([]uint16{2, 3, 4, 6, 200, 201, 202, 228, 229, 231, 235, 300, 301, 303}, id) {
				return fmt.Errorf("protected or unsupported session on %s", change.Date)
			}
		}
		prev = change.Date
	}
	return nil
}

func (r fixtureReader) calendarIDs(team uintptr) (uint32, uint32) {
	owner := r.ptr(r.ptr(r.ptr(r.ptr(r.base+0x58cd8d0)+32)) + 0x78)
	managerID := uint32(r.ptr(owner+0x448)) | 0x01000000
	teamID := uint32(r.ptr(team+8)) | 0x18000000
	return teamID, managerID
}

// FM 27.2.1 keeps the last Begin snapshot in the manager's training action
// after Cancel releases it. Read only the team identity, week date and active flag.
func (r fixtureReader) trainingSnapshot(team uintptr) (string, bool) {
	owner := r.ptr(r.ptr(r.ptr(r.ptr(r.base+0x58cd8d0)+32)) + 0x78)
	first, end := r.ptr(owner+0x200), r.ptr(owner+0x208)
	if owner == 0 || first == 0 || end-first > 128*8 || (end-first)%8 != 0 {
		return "", false
	}
	for p := first; p < end; p += 8 {
		action := r.ptr(p)
		if r.ptr(action) == r.base+0x4f4d428 && r.ptr(action+8) == owner && r.ptr(action+0xe0) == team {
			return fixtureDate(uint32(r.ptr(action + 0x134))), byte(r.ptr(action+0x180)) != 0
		}
	}
	return "", false
}

// Request only missing weeks. Never use a session edit to populate the calendar.
func (r fixtureReader) prepareWeeks(pid uint32, team, club uintptr, plan *TrainingPlan, days map[string][3]uint16) (object, error) {
	teamID, managerID := r.calendarIDs(team)
	today, _ := time.Parse(time.DateOnly, plan.Today)
	end, _ := time.Parse(time.DateOnly, plan.End)
	for d := today.AddDate(0, 0, 1); !d.After(end); d = d.AddDate(0, 0, 1) {
		date := d.Format(time.DateOnly)
		if _, ok := days[date]; ok {
			continue
		}
		if r.club() != club || uint32(r.ptr(team+12)) != plan.Team || fixtureDate(uint32(r.ptr(r.base+0x5884560))) != plan.Today {
			return nil, errors.New("career changed; refresh fixtures")
		}
		if err := sendTraining(10, pid, teamID, managerID, d, 0, [3]uint16{}, 300, plan); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(2 * time.Second)
		for {
			time.Sleep(50 * time.Millisecond)
			days = r.trainingDays(team)
			if _, ok := days[date]; ok {
				break
			}
			if time.Now().After(deadline) {
				return nil, fmt.Errorf("FM did not load %s. No sessions applied. Refresh and choose an earlier end date", date)
			}
		}
	}
	return object{"days": days}, nil
}

func (r fixtureReader) applyTraining(pid uint32, team, club uintptr, plan *TrainingPlan) (object, error) {
	teamID, managerID := r.calendarIDs(team)
	count := 0
	for _, change := range plan.Changes {
		date, _ := time.Parse(time.DateOnly, change.Date)
		expected := [3]uint16(change.From)
		// Clear extra sessions first, so category caps don't block the replacement.
		for _, i := range []int{2, 1, 0} {
			next := change.To[i]
			if next == expected[i] {
				continue
			}
			if _, editing := r.trainingSnapshot(team); editing {
				return nil, fmt.Errorf("stopped after %d verified changes: FM edit open", count)
			}
			current, ok := r.trainingDays(team)[change.Date]
			if !ok || current != expected || r.club() != club || uint32(r.ptr(team+12)) != plan.Team ||
				fixtureDate(uint32(r.ptr(r.base+0x5884560))) != plan.Today {
				return nil, fmt.Errorf("stopped after %d verified changes: calendar changed; refresh", count)
			}
			if err := sendTraining(9, pid, teamID, managerID, date, byte(i), expected, next, plan); err != nil {
				return nil, fmt.Errorf("stopped after %d verified changes: %w", count, err)
			}
			old := expected[i]
			expected[i] = next
			deadline := time.Now().Add(3 * time.Second)
			for {
				time.Sleep(50 * time.Millisecond)
				actual, found := r.trainingDays(team)[change.Date]
				if found && actual == expected {
					break
				}
				if !found || actual != current || time.Now().After(deadline) {
					return nil, fmt.Errorf("FM did not confirm %s slot %d (%d→%d; current %v; read %v); %d earlier changes verified. Refresh fixtures and check FM",
						change.Date, i+1, old, next, current, actual, count)
				}
			}
			count++
		}
	}
	return object{"verified": count}, nil
}

func trainingPacket(command byte, pid, team, manager uint32, date time.Time, slot byte, expected [3]uint16, next uint16, plan *TrainingPlan) ([]byte, error) {
	today, err := time.Parse(time.DateOnly, plan.Today)
	if err != nil || slot > 2 || (command != 6 && command != 9 && command != 10) {
		return nil, errors.New("invalid training request")
	}
	buf := []byte{command}
	buf = binary.LittleEndian.AppendUint32(buf, pid)
	buf = binary.LittleEndian.AppendUint32(buf, team)
	buf = binary.LittleEndian.AppendUint32(buf, manager)
	buf = binary.LittleEndian.AppendUint16(buf, uint16(date.Unix()/86400))
	buf = append(buf, slot)
	buf = binary.LittleEndian.AppendUint16(buf, expected[slot])
	buf = binary.LittleEndian.AppendUint16(buf, next)
	if command != 6 {
		buf = binary.LittleEndian.AppendUint32(buf, plan.Team)
		buf = binary.LittleEndian.AppendUint16(buf, uint16(today.Unix()/86400))
		for _, id := range expected {
			buf = binary.LittleEndian.AppendUint16(buf, id)
		}
	}
	return buf, nil
}

func sendTraining(command byte, pid, team, manager uint32, date time.Time, slot byte, expected [3]uint16, next uint16, plan *TrainingPlan) error {
	buf, err := trainingPacket(command, pid, team, manager, date, slot, expected, next, plan)
	if err != nil {
		return err
	}
	pipe, err := os.OpenFile(`\\.\pipe\LazyFM27.Scout`, os.O_RDWR, 0)
	if err != nil {
		return errors.New("FM plugin unavailable")
	}
	defer pipe.Close()
	if _, err = pipe.Write(buf); err != nil {
		return err
	}
	var status [1]byte
	if _, err = io.ReadFull(pipe, status[:]); err != nil {
		return errors.New("no training response; update the DLL and restart FM")
	}
	if status[0] == 1 {
		return nil
	}
	message, err := readPipeText(pipe, 4096)
	if err != nil {
		return err
	}
	return errors.New(message)
}
