package main

import "testing"

func TestMyClubSquadMembership(t *testing.T) {
	meta := object{"myClub": "City", "myClubGender": 0}
	for _, tc := range []struct {
		player object
		want   bool
	}{
		{object{"club": "City", "clubId": 1}, true},
		{object{"club": "City", "clubId": 1, "gender": 1}, false},
		{object{"club": "Other", "clubId": 2, "ownerClub": "City", "ownerClubId": 1}, true},
	} {
		if got := matchesMyClub(tc.player, meta, 1, "city"); got != tc.want {
			t.Fatalf("membership %v = %v, want %v", tc.player, got, tc.want)
		}
	}
	if domainPlayerMatchesClub(object{"club": "City", "gender": 1}, "City", meta) {
		t.Fatal("analysis mixed same-name mens and womens teams")
	}
}

func TestLoanSquadUsesOwnerTeam(t *testing.T) {
	meta := object{"myClub": "City"}
	player := object{"club": "Chelsea", "ownerClub": "City", "ownerTeamType": 11,
		"_domain": object{"teamGroup": "first"}}
	if got := squadTeamGroup(player, meta); got != "youth" {
		t.Fatalf("loan squad group = %s, want youth", got)
	}
	if teamGroup(10) != "res" {
		t.Fatal("U21 team type 10 must be classified as reserve")
	}
	if teamGroup(12) != "res" {
		t.Fatal("U23 team type 12 must be classified as reserve")
	}
	if teamGroup(11) != "youth" {
		t.Fatal("U18 team type 11 must stay in youth")
	}
	if teamGroup(13) != "youth" {
		t.Fatal("U19/youth team type 13 must be classified as youth")
	}
	if teamGroup(30) != "res" {
		t.Fatal("reserve type 30 must not be classified as youth")
	}
}

func TestYouthFlagOverridesTeamType(t *testing.T) {
	player := object{
		"teamType": 10,
		"isYouth":  true,
		"_domain":  object{"teamGroup": "res"},
	}
	if got := playerTeamGroup(player); got != "youth" {
		t.Fatalf("player with youth flag = %v, want youth", got)
	}
	if got := squadTeamGroup(player, object{"myClub": "City"}); got != "youth" {
		t.Fatalf("my-club squad group with youth flag = %v, want youth", got)
	}
}

func TestShortlistComparisonIgnoresClubTeamFilter(t *testing.T) {
	for _, group := range []string{"res", "youth"} {
		app := &App{domainSnapshot: object{"players": []any{
			object{"id": 1, "club": "City", "posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"teamGroup": group, "metaByPosition": object{"ST": 10}}},
			object{"id": 2, "club": "Chelsea", "posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 12}}},
		}}}
		result, err := app.CalculateComparisonRows(object{
			"groups": []any{group}, "positions": []any{"ST"}, "threshold": 15,
			"sources": object{"club": object{"ids": []any{1}, "club": "City"},
				"shortlist": object{"ids": []any{2}, "club": "City"}},
			"limits": object{"club": object{"ST": 5}, "shortlist": object{"ST": 5}},
		})
		if err != nil { t.Fatal(err) }
		if rows := asSlice(asObject(result["shortlist"])["ST"]); len(rows) != 1 || rows[0] != 2 {
			t.Fatalf("%s shortlist rows = %v, want [2]", group, rows)
		}
	}
}

func TestBestXIRequestKeepsSelectedGenderSeparate(t *testing.T) {
	app := &App{domainSnapshot: object{
		"meta": object{"myClub": "City", "myClubGender": 0},
		"players": []any{
			object{"id": 1, "club": "City", "gender": 0, "teamType": 0,
				"_domain": object{"teamGroup": "first"}},
			object{"id": 2, "club": "City", "gender": 1, "teamType": 0,
				"_domain": object{"teamGroup": "first"}},
			object{"id": 3, "club": "Other", "gender": 1, "teamType": 0,
				"_domain": object{"teamGroup": "first"}},
		},
	}}
	result, err := app.CalculateBestXI(object{
		"ids": []any{1, 2, 3}, "club": "city", "gender": 1,
		"groups": []any{"first"}, "auto": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ids := asSlice(result["squadIds"]); len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("women's squad IDs = %v, want [2]", ids)
	}
}

func TestComparisonRowsAppliesGenderSelection(t *testing.T) {
	app := &App{domainSnapshot: object{
		"meta": object{"myClub": "City", "myClubGender": 0},
		"players": []any{
			object{"id": 1, "club": "City", "gender": 0, "teamType": 0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"teamGroup": "first"}},
			object{"id": 2, "club": "City", "gender": 1, "teamType": 0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"teamGroup": "first"}},
			object{"id": 3, "club": "Other", "gender": 1, "teamType": 0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"teamGroup": "first"}},
		},
	}}
	result, err := app.CalculateComparisonRows(object{
		"gender": 1, "groups": []any{"first"}, "positions": []any{"ST"}, "threshold": 15,
		"sources": object{
			"club": object{"ids": []any{1, 2}, "club": "City"},
			"shortlist": object{"ids": []any{3}, "club": "City"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if rows := asSlice(asObject(result["club"])["ST"]); len(rows) != 1 || rows[0] != 2 {
		t.Fatalf("club rows = %v, want [2]", rows)
	}
	if rows := asSlice(asObject(result["shortlist"])["ST"]); len(rows) != 1 || rows[0] != 3 {
		t.Fatalf("shortlist rows = %v, want [3]", rows)
	}
}
