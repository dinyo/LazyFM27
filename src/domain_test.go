package main

import (
	"math"
	"testing"
)

func TestMatchLabGroupOverrides(t *testing.T) {
	weights := object{"Pace": 12}
	preset, err := compileMetaPreset(object{
		"baseline":         8,
		"position_weights": object{"GK": weights, "WB": weights, "AMC": weights},
		"group_scale":      object{"GK": 1, "WB": 1, "AMC": 1},
		"proficiency_test": object{
			"segments": []any{object{"from": 10, "to": 20, "pts": .38}},
			"by_group": object{"GK": []any{object{"from": 15, "to": 20, "pts": 4.104}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	player := object{"attrs": object{"Pace": 8}, "posProficiency": object{"GK": 15, "WBL": 15, "AMC": 15}}
	enrichPlayer(player, preset, object{})
	scores := asObject(metaDomainPatch(asObject(player["_domain"]))["metaByPosition"])
	for pos, want := range map[string]float64{"GK": -4.104, "AMC": -.19, "WBL": -.19} {
		if got, ok := domainNumber(scores[pos]); !ok || math.Abs(got-want) > 1e-8 {
			t.Fatalf("%s: got %v, want %v", pos, scores[pos], want)
		}
	}
}

func TestMatchLabSkipsUnknownAttributes(t *testing.T) {
	preset, err := compileMetaPreset(object{
		"baseline": 8, "ignore_zero_attributes": true,
		"group_scale":      object{"AM": 1},
		"position_weights": object{"AM": object{"Vision": 12, "Pace": 12}},
	})
	if err != nil {
		t.Fatal(err)
	}
	player := object{"attrs": object{"Vision": 0, "Pace": 7}}
	if score, ok := scoreForGroup(player, preset, "AM", "AMR"); !ok || score != -1 {
		t.Fatalf("expected only Pace contribution, got %v, ok=%v", score, ok)
	}
}

func TestMetaDefaultPrioritizesProficiency(t *testing.T) {
	preset, err := compileMetaPreset(object{
		"baseline": 8, "group_scale": object{"AM": 1, "DC": 1},
		"position_weights": object{"AM": object{"Pace": 12}, "DC": object{"JumpingReach": 12}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for prof, want := range map[int]float64{1: -2, 19: -2, 20: 10} {
		p := object{
			"posProficiency": object{"AMR": 20, "DC": prof},
			"attrs":          object{"Pace": 6, "JumpingReach": 18},
		}
		enrichPlayer(p, preset, object{})
		d := asObject(p["_domain"])
		wantPosition := "AMR"
		if prof == 20 {
			wantPosition = "DC"
		}
		if metaDomainPatch(d)["metaPosition"] != wantPosition {
			t.Fatalf("expected %s in preset update, got %v", wantPosition, d["metaPosition"])
		}
		for _, key := range []string{"meta", "metaPa"} {
			if d[key] != want || asObject(d[key+"ByPosition"])["DC"] != 10.0 {
				t.Errorf("%s at DC proficiency %d: got %v, want %v; DC should remain selectable", key, prof, d[key], want)
			}
		}
	}
}

func TestCompileMetaPresetAndScore(t *testing.T) {
	preset, err := compileMetaPreset(object{
		"baseline":             8,
		"proficiency_baseline": 20,
		"group_scale":          object{"ST": 1},
		"proficiency_test":     object{"points": 5, "range": 5},
		"position_weights": object{
			"ST": object{"Finishing": 12},
		},
		"synergies": object{
			"ST": []any{
				object{"attributes": []any{"Finishing", "Composure"}, "from": 12, "to": 16, "points": 2},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	player := object{
		"attrs":          object{"Finishing": 14.0, "Composure": 16.0},
		"posProficiency": object{"ST": 15.0},
	}
	score, ok := scoreForGroup(player, preset, "ST", "ST")
	if !ok {
		t.Fatal("expected a score")
	}
	// Finishing points: 14-8 = 6. Synergy: 1.
	// Proficiency points: (15-20) * (5/5) = -5.
	if math.Abs(score-2) > 1e-9 {
		t.Fatalf("score = %v, want 2", score)
	}
}

// FM27 has separate men's (small id) and women's (2e9 id) club objects with
// the same name. clubId must follow the player's division first, then gender,
// never just the name — otherwise a men's squad lands on the women's row.
func TestAdaptScoutDumpAssignsClubIDByGender(t *testing.T) {
	dump := object{
		"meta": object{"myClub": "Arsenal"},
		"players": []any{
			object{"id": 1, "club": "Arsenal", "div": "Premier League"},                                        // man: no gender field
			object{"id": 2, "club": "Arsenal", "div": "Barclays Women's Super League", "gender": 1.0},          // woman
			object{"id": 3, "club": "Solo FC", "div": "Novira Cymru Premier"},                                   // man, only women's row exists
			object{"id": 4, "club": "Penybont", "div": "Novira Cymru Premier", "ownerClub": "Arsenal"},          // owner resolution too
		},
		"staff": []any{},
		"clubs": []any{
			object{"id": 602.0, "name": "Arsenal", "div": "Premier League"},
			object{"id": 2000104296.0, "name": "Arsenal", "div": "Barclays Women's Super League"},
			object{"id": 2000314830.0, "name": "Solo FC", "div": "North Wales Women's League East"},
			object{"id": 74032529.0, "name": "Penybont", "div": "Genero Adran South"},
		},
	}
	adaptScoutDump(dump)
	players := asRows(dump["players"])
	if got := players[0]["clubId"]; got != 602.0 {
		t.Fatalf("man clubId = %v, want 602 (men's row)", got)
	}
	if got := players[1]["clubId"]; got != 2000104296.0 {
		t.Fatalf("woman clubId = %v, want 2000104296 (women's row)", got)
	}
	if got := players[2]["clubId"]; got != 2000314830.0 {
		t.Fatalf("man without men's row clubId = %v, want fallback 2000314830", got)
	}
	if got := players[3]["ownerClubId"]; got != 602.0 {
		t.Fatalf("ownerClubId = %v, want 602 (men's row by division/gender)", got)
	}
}

func TestAdaptScoutDumpNormalizesFieldsAndSynthesizesClubs(t *testing.T) {
	dump := object{
		"meta": object{"myClub": "Town FC"},
		"players": []any{
			object{
				"id": 1, "club": "Town FC", "div": "League", "clubRep": 100,
				"posArr": []any{"GK", "ST"}, "posNat": []any{18.0, 14.0},
				"listed": true, "askingPrice": 2_500_000.0,
				"playingTimeHappiness":       "Content",
				"playingTimeHappinessStatus": "Happy with playing time",
				"playingTimeHappinessSource": "bepinex-ui-channel",
			},
		},
		"staff": []any{
			object{"id": 2, "prefJob": []any{2.0}, "jobPrefs": []any{0.0, 0.0, 16.0}},
		},
		"clubs": []any{},
	}

	adaptScoutDump(dump)
	player := asRows(dump["players"])[0]
	if got := asObject(player["posProficiency"])["GK"]; got != 18.0 {
		t.Fatalf("GK proficiency = %v, want 18", got)
	}
	if got := player["fee"]; got != 2_500_000.0 {
		t.Fatalf("fee = %v, want asking price", got)
	}
	if got := player["clubId"]; got != 1 {
		t.Fatalf("club id = %v, want 1", got)
	}
	staff := asRows(dump["staff"])[0]
	if got := asSlice(staff["preferredJobFamily"]); len(got) != 1 || got[0] != 2 {
		t.Fatalf("preferred job family = %v, want [2]", got)
	}
	if got := asObject(staff["jobInterests"])["Coach"]; got != 16.0 {
		t.Fatalf("coach interest = %v, want 16", got)
	}
	if got := asObject(dump["meta"])["playerValueSource"]; got != syntheticValueSource {
		t.Fatalf("value source = %v", got)
	}
	if got := player["playingTimeHappiness"]; got != "Content" {
		t.Fatalf("playing-time happiness = %v, want Content", got)
	}
	if got := player["playingTimeHappinessStatus"]; got != "Happy with playing time" {
		t.Fatalf("playing-time happiness status = %v", got)
	}
	if got := player["playingTimeHappinessSource"]; got != "bepinex-ui-channel" {
		t.Fatalf("playing-time happiness source = %v", got)
	}
}

func TestEnrichPlayerUsesGoDomainCalculations(t *testing.T) {
	preset, err := compileMetaPreset(object{
		"baseline":             8,
		"proficiency_baseline": 20,
		"group_scale":          object{"ST": 1},
		"proficiency_test":     object{"points": 0, "range": 5},
		"position_weights":     object{"ST": object{"Finishing": 12}},
	})
	if err != nil {
		t.Fatal(err)
	}
	player := object{
		"id": 1, "birthYear": 2007.0, "birthDoy": 300.0,
		"ca": 100.0, "pa": 130.0, "teamType": 0.0,
		"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
		"attrs": object{"Finishing": 18.0},
	}
	if score, ok := scoreForGroup(player, preset, "ST", "ST"); !ok || score != 10 {
		t.Fatalf("precomputed ST score = %v, valid=%v, coefficients=%#v", score, ok, preset.coefficients)
	}
	enrichPlayer(player, preset, object{"gameYear": 2027.0, "gameDate": "2027-06-15"})
	domain := asObject(player["_domain"])
	populatePlayerDetails(player, preset, domain)
	if got := domain["age"]; got != 19.0 {
		t.Fatalf("age = %v, want 19", got)
	}
	if got := domain["teamGroup"]; got != "first" {
		t.Fatalf("team group = %v, want first", got)
	}
	if got := asObject(domain["metaByPosition"])["ST"]; got != 10.0 {
		t.Fatalf("ST meta = %v, want 10; positions=%v groups=%v scores=%v", got, playerPositions(player), metaGroupByPosition, domain["metaByPosition"])
	}
	populatePlayerDetails(player, preset, domain)
	if got := asObject(domain["projectedAttrs"])["Finishing"]; got == nil {
		t.Fatal("expected Go to calculate projected attributes")
	}
	if rows := domain["metaPositionRows"].([]any); len(rows) != 1 {
		t.Fatalf("position score rows = %d, want 1", len(rows))
	}
}

func TestEnrichPlayerReusesGroupScoresWithoutChangingPositionResults(t *testing.T) {
	preset, err := compileMetaPreset(object{
		"baseline":             8,
		"proficiency_baseline": 20,
		"group_scale":          object{"FB": 1, "AM": 1},
		"proficiency_test":     object{"points": 5, "range": 5},
		"position_weights": object{
			"FB": object{"Pace": 10},
			"AM": object{"Finishing": 12},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	player := object{
		"id": 7, "ca": 100.0, "pa": 140.0, "teamType": 0.0,
		"posArr":         []any{"DL", "DR", "AML", "AMR"},
		"posProficiency": object{"DL": 14.0, "DR": 20.0, "AML": 15.0, "AMR": 18.0},
		"attrs":          object{"Pace": 15.0, "Finishing": 16.0},
	}
	meta := object{"gameYear": 2027.0, "gameDate": "2027-06-15"}
	positions := playerPositions(player)
	projection := preset.projectAttributes(player, playerAge(player, meta), positions)
	wantScores, wantPAScores := object{}, object{}
	for _, position := range positions {
		group := metaGroupByPosition[position]
		want, ok := scoreForGroup(player, preset, group, position)
		projected, projectedOK := scoreForGroupWithAttrs(player, projection, preset, group, position)
		wantPA, wantPAOK := 0.0, false
		if projectedOK {
			wantPA, wantPAOK = math.Max(want, projected), true
		} else if ok {
			wantPA, wantPAOK = want, true
		}
		if ok {
			wantScores[position] = want
		}
		if wantPAOK {
			wantPAScores[position] = wantPA
		}
	}
	enrichPlayer(player, preset, meta)
	domain := asObject(player["_domain"])
	for _, position := range positions {
		got, gotOK := domainNumber(asObject(domain["metaByPosition"])[position])
		want, wantOK := domainNumber(wantScores[position])
		if wantOK != gotOK || wantOK && math.Abs(want-got) > 1e-9 {
			t.Errorf("%s meta = %v (%v), want %v (%v)", position, got, gotOK, want, wantOK)
		}
		gotPA, gotPAOK := domainNumber(asObject(domain["metaPaByPosition"])[position])
		wantPA, wantPAOK := domainNumber(wantPAScores[position])
		if wantPAOK != gotPAOK || wantPAOK && math.Abs(wantPA-gotPA) > 1e-9 {
			t.Errorf("%s PA meta = %v (%v), want %v (%v)", position, gotPA, gotPAOK, wantPA, wantPAOK)
		}
	}
}

func TestApplyDomainFiltersFiltersAndSortsInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"meta": object{"myClub": "Town FC"},
		"players": []any{
			object{
				"id": 1, "name": "Zed", "club": "Town FC", "ca": 120.0,
				"_domain": object{"age": 20.0, "free": false, "eu": true, "clubLabel": "Town FC", "teamGroup": "first", "meta": 10.0, "metaByPosition": object{"ST": 10.0}},
			},
			object{
				"id": 2, "name": "Alex", "club": "Town FC", "ca": 90.0,
				"_domain": object{"age": 18.0, "free": false, "eu": false, "clubLabel": "Town FC", "teamGroup": "first", "meta": 15.0, "metaByPosition": object{"ST": 15.0}},
			},
			object{
				"id": 3, "name": "Hidden", "worldRep": 65535.0,
				"_domain": object{"age": 17.0, "free": true, "teamGroup": "first"},
			},
		},
		"staff": []any{},
	}}
	ids, err := app.ApplyDomainFilters(object{
		"mode": "players",
		"filters": object{
			"ageMin": 0, "ageMax": 99, "caMin": 0, "caMax": 999,
			"paMin": 0, "paMax": 999, "metaMin": 0, "metaMax": 99,
			"metaPaMin": 0, "metaPaMax": 99,
		},
		"sortKey": "name", "sortDir": 1,
		"shortlist": []any{}, "history": object{"enabled": false, "map": object{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 1 {
		t.Fatalf("sorted IDs = %v, want [2 1]", ids)
	}

	ids, err = app.ApplyDomainFilters(object{
		"mode": "players",
		"filters": object{
			"ageMin": 0, "ageMax": 99, "caMin": 0, "caMax": 999,
			"paMin": 0, "paMax": 999, "metaMin": 12, "metaMax": 99,
			"metaPaMin": 0, "metaPaMax": 99,
		},
		"metaViewPos": "ST", "sortKey": "ca", "sortDir": -1,
		"shortlist": []any{}, "history": object{"enabled": false, "map": object{}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("filtered IDs = %v, want [2]", ids)
	}
}

func TestNationalityGroups(t *testing.T) {
	match := selectedNationFilter(object{"ukIrelandOnly": true, "overseasOnly": true})
	if !match(object{"natId": 765.0}) || !match(object{"natIds": []any{390, 214394}}) ||
		!match(object{"nat": []any{"Bermuda"}}) || match(object{"natId": 129523}) {
		t.Fatal("unexpected UK, Ireland or overseas nationality match")
	}
}

func TestApplyDomainFiltersSupportsAdvancedRangesAttributesAndGender(t *testing.T) {
	app := &App{domainSnapshot: object{
		"meta": object{},
		"players": []any{
			object{
				"id": 1, "name": "Male prospect", "gender": 0, "club": "Town",
				"height": 180.0, "foot": "Left", "value": 1_000_000.0,
				"ambition": 10.0,
				"attrs":    object{"Acceleration": 15.0},
				"_domain":  object{"age": 19.0, "free": false, "eu": true},
			},
			object{
				"id": 2, "name": "Female prospect", "gender": 1, "club": "Town",
				"height": 190.0, "foot": "Right", "value": 2_000_000.0,
				"ambition": 18.0,
				"attrs":    object{"Acceleration": 19.0},
				"_domain":  object{"age": 20.0, "free": false, "eu": true},
			},
		},
		"staff": []any{},
	}}
	request := object{
		"mode": "players",
		"filters": object{
			"ageMin": 0, "ageMax": 99, "caMin": 0, "caMax": 999,
			"paMin": 0, "paMax": 999, "metaMin": 0, "metaMax": 99,
			"metaPaMin": 0, "metaPaMax": 99,
			"heightMin": 185, "heightMax": 200, "foot": "right",
			"valueMin": 1_500_000.0,
			"advF": []any{
				object{"k": "Acceleration", "min": 18.0, "max": nil},
				object{"k": "Ambition", "min": 15.0, "max": 20.0},
			},
		},
		"genderPreference": "men",
		"sortKey":          "name", "sortDir": 1,
		"shortlist": []any{}, "history": object{"enabled": false, "map": object{}},
	}
	ids, err := app.ApplyDomainFilters(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("gender preference filtered rows = %v, want none", ids)
	}

	asObject(request["filters"])["gender"] = "v"
	ids, err = app.ApplyDomainFilters(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("advanced-filter result = %v, want [2]", ids)
	}
}

func TestApplyDomainFiltersSupportsLoanStatus(t *testing.T) {
	app := &App{domainSnapshot: object{
		"meta": object{},
		"players": []any{
			object{"id": 1, "name": "Loaned", "club": "Borrowing FC", "ownerClub": "Parent FC"},
			object{"id": 2, "name": "Not loaned", "club": "Parent FC", "ownerClub": "Parent FC"},
			object{"id": 3, "name": "No parent", "club": "Parent FC"},
		},
		"staff": []any{},
	}}
	filters := object{
		"ageMin": 0, "ageMax": 99, "caMin": 0, "caMax": 999,
		"paMin": 0, "paMax": 999, "metaMin": 0, "metaMax": 99,
		"metaPaMin": 0, "metaPaMax": 99, "loanStatus": "loan",
	}
	request := object{
		"mode":    "players",
		"filters": filters,
		"sortKey": "id", "sortDir": 1,
		"shortlist": []any{}, "history": object{"enabled": false, "map": object{}},
	}
	ids, err := app.ApplyDomainFilters(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("loan-status filtered IDs = %v, want [1]", ids)
	}
	filters["loanStatus"] = "notLoan"
	ids, err = app.ApplyDomainFilters(request)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 || ids[0] != 2 || ids[1] != 3 {
		t.Fatalf("not-loan filtered IDs = %v, want [2 3]", ids)
	}
}

func TestCalculateBestXIUsesGoScoresAndExcludesStartersFromRemaining(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 7, "name": "Striker", "attrs": object{"Finishing": 18.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{
					"metaByPosition":   object{"ST": 16.5},
					"metaPaByPosition": object{"ST": 18.0},
				},
			},
		},
	}}
	result, err := app.CalculateBestXI(object{
		"ids":       []any{7},
		"formation": asSlice(domainMustFormation("4-2-4")),
		"threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	meta, ok := result["meta"].(*domainLineupResult)
	if !ok || meta.Filled != 1 {
		t.Fatalf("meta lineup = %#v, want one filled slot", result["meta"])
	}
	pa, ok := result["metapa"].(*domainLineupResult)
	if !ok || pa.Filled != 1 || pa.Score != 18 {
		t.Fatalf("PA lineup = %#v, want one filled slot scoring 18", result["metapa"])
	}
	remaining := asObject(result["remaining"])
	for _, mode := range []string{"meta", "metapa"} {
		groups := asSlice(remaining[mode])
		for _, rawGroup := range groups {
			for _, rawRow := range asSlice(asObject(rawGroup)["rows"]) {
				if idKey(asObject(rawRow)["playerId"]) == "7" {
					t.Fatalf("starting player appears in %s remaining list", mode)
				}
			}
		}
	}
}

func TestCalculateBestXIFiltersSquadAndIgnoredPlayersInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "club": "Town FC", "teamType": 0.0, "attrs": object{"Finishing": 18.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 19.0}, "metaPaByPosition": object{"ST": 19.0}},
			},
			object{
				"id": 2, "club": "Town FC", "teamType": 0.0, "attrs": object{"Finishing": 10.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 10.0}, "metaPaByPosition": object{"ST": 10.0}},
			},
			object{
				"id": 3, "club": "Rival FC", "teamType": 0.0, "attrs": object{"Finishing": 20.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 20.0}, "metaPaByPosition": object{"ST": 20.0}},
			},
			object{
				"id": 4, "club": "Town FC", "teamType": 1.0, "attrs": object{"Finishing": 17.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "res", "metaByPosition": object{"ST": 18.0}, "metaPaByPosition": object{"ST": 18.0}},
			},
		},
	}}
	result, err := app.CalculateBestXI(object{
		"ids": []any{1, 2, 3, 4}, "club": "town fc",
		"groups": []any{"first"}, "ignoredIds": []any{1},
		"formation": asSlice(domainMustFormation("4-2-4")), "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	meta := result["meta"].(*domainLineupResult)
	lineupIDs := []string{}
	for _, rawSlot := range meta.Lineup {
		if id := asObject(rawSlot)["playerId"]; id != nil {
			lineupIDs = append(lineupIDs, idKey(id))
		}
	}
	if meta.Filled != 1 || len(lineupIDs) != 1 || lineupIDs[0] != "2" {
		t.Fatalf("filtered meta lineup = %#v; want only Town FC first-team player 2", meta)
	}
	if got := asSlice(result["squadIds"]); len(got) != 2 || idKey(got[0]) != "1" || idKey(got[1]) != "2" {
		t.Fatalf("squad IDs = %v, want [1 2]", got)
	}
	if got := asSlice(result["ignoredIds"]); len(got) != 1 || idKey(got[0]) != "1" {
		t.Fatalf("ignored IDs = %v, want [1]", got)
	}
	if got := asSlice(result["activeSquadIds"]); len(got) != 1 || idKey(got[0]) != "2" {
		t.Fatalf("active squad IDs = %v, want [2]", got)
	}
}

func domainMustFormation(key string) []any {
	constants, err := loadDomainConstants()
	if err != nil {
		panic(err)
	}
	slots := constants.Formations[key]
	result := make([]any, 0, len(slots))
	for _, slot := range slots {
		result = append(result, object{
			"role": slot.Role, "line": slot.Line, "side": slot.Side,
			"t": slot.T, "l": slot.L,
		})
	}
	return result
}

func TestDomainRankValuesUsesGoSnapshotAndPosition(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{"id": 1, "ca": 150.0, "_domain": object{"metaByPosition": object{"ST": 11.0}}},
			object{"id": 2, "ca": 120.0, "_domain": object{"metaByPosition": object{"ST": 18.0}}},
			object{"id": 3, "ca": 100.0, "_domain": object{"metaByPosition": object{"GK": 20.0}}},
		},
		"staff": []any{object{"id": 4, "ca": 140.0}, object{"id": 5, "ca": 100.0}},
	}}
	values, err := app.DomainRankValues(object{
		"metric": "meta", "population": "players", "position": "ST",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0] != 18 || values[1] != 11 {
		t.Fatalf("ST ranking = %v, want [18 11]", values)
	}
	values, err = app.DomainRankValues(object{
		"metric": "ca", "population": "staff",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 2 || values[0] != 140 || values[1] != 100 {
		t.Fatalf("staff CA ranking = %v, want [140 100]", values)
	}
}

func TestCalculateSquadAnalysisReturnsGoMembershipAndAggregates(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "ca": 100.0, "pa": 140.0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 17.0},
				"_domain": object{"age": 20.0, "teamGroup": "first", "metaByPosition": object{"ST": 12.0}, "metaPaByPosition": object{"ST": 15.0}},
			},
			object{
				"id": 2, "ca": 80.0, "pa": 130.0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 14.0},
				"_domain": object{"age": 18.0, "teamGroup": "res", "metaByPosition": object{"ST": 10.0}, "metaPaByPosition": object{"ST": 13.0}},
			},
		},
	}}
	result, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "groups": []any{"first"},
		"positions": []any{"ST"}, "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := asObject(result["summary"])
	if summary["size"] != 1 || asObject(summary["ca"])["average"] != 100.0 {
		t.Fatalf("summary = %#v, expected one first-team player with CA 100", summary)
	}
	position := asObject(asObject(result["positions"])["ST"])
	if ids := asSlice(position["ids"]); len(ids) != 1 || ids[0] != 1 {
		t.Fatalf("ST IDs = %v, want [1]", ids)
	}
	if average := asObject(asObject(position["stats"])["metapa"])["average"]; average != 15.0 {
		t.Fatalf("ST PA meta average = %v, want 15", average)
	}
}

func TestSquadAnalysisBackupExcludesPrimaryAndIgnoresUnavailable(t *testing.T) {
	players := []any{}
	for id := 1; id <= 2; id++ {
		players = append(players, object{
			"id": id, "posArr": []any{"GK"}, "posProficiency": object{"GK": 20.0},
			"injured": true, "attrs": object{"reflexes": 15.0},
			"_domain": object{"teamGroup": "first", "metaByPosition": object{"GK": float64(30 - id)}},
		})
	}
	formation := []any{object{"role": "gk", "line": "gk", "side": "C", "t": 90, "l": 50}}
	for i := 0; i < 10; i++ {
		formation = append(formation, object{"role": "af", "line": "fw", "side": "C", "t": 15, "l": 50})
	}
	app := &App{domainSnapshot: object{"players": players}}
	result, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "groups": []any{"first"}, "formation": formation,
		"threshold": 15, "ignoredIds": []any{1, 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	lineups := asObject(result["lineups"])
	primary := lineups["primary"].(*domainLineupResult)
	backup := lineups["backup"].(*domainLineupResult)
	if primary.Filled != 1 || backup.Filled != 1 {
		t.Fatalf("expected one goalkeeper in each XI: primary=%d backup=%d", primary.Filled, backup.Filled)
	}
	first := assignedDomainPlayers(primary)
	second := assignedDomainPlayers(backup)
	if !first["1"] || !second["2"] || second["1"] {
		t.Fatalf("unexpected XI membership: primary=%v backup=%v", first, second)
	}
}

func TestCalculateSquadAnalysisDerivesOrderedPositionsFromFormationInGo(t *testing.T) {
	app := &App{domainSnapshot: object{"players": []any{}}}
	formation := []any{
		object{"role": "gk", "line": "gk", "side": "C", "t": 90, "l": 50},
		object{"role": "fb", "line": "df", "side": "L", "t": 75, "l": 15},
		object{"role": "cd", "line": "df", "side": "CL", "t": 75, "l": 35},
		object{"role": "cd", "line": "df", "side": "CR", "t": 75, "l": 65},
		object{"role": "fb", "line": "df", "side": "R", "t": 75, "l": 85},
		object{"role": "dm", "line": "dm", "side": "C", "t": 55, "l": 50},
		object{"role": "cm", "line": "cm", "side": "C", "t": 45, "l": 50},
		object{"role": "wing", "line": "cm", "side": "L", "t": 45, "l": 20},
		object{"role": "wing", "line": "am", "side": "R", "t": 30, "l": 80},
		object{"role": "am", "line": "am", "side": "C", "t": 30, "l": 50},
		object{"role": "af", "line": "st", "side": "C", "t": 10, "l": 50},
	}
	result, err := app.CalculateSquadAnalysis(object{
		"formation": formation, "groups": []any{"first"}, "ids": []any{}, "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	got := result["positionOrder"].([]string)
	want := []string{"GK", "DC", "DL", "DR", "DM", "MC", "ML", "AMR", "AMC", "ST"}
	if len(got) != len(want) {
		t.Fatalf("positions = %v, want %v", got, want)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("positions = %v, want %v", got, want)
		}
	}
}

func TestCalculateBestXIExcludesLoanedPlayers(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "club": "Town FC", "ownerClub": "Parent FC", "teamType": 0.0,
				"attrs": object{"Finishing": 20.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 20.0}, "metaPaByPosition": object{"ST": 20.0}},
			},
			object{
				"id": 2, "club": "Town FC", "ownerClub": "Town FC", "teamType": 0.0,
				"attrs": object{"Finishing": 10.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 10.0}, "metaPaByPosition": object{"ST": 10.0}},
			},
		},
	}}
	result, err := app.CalculateBestXI(object{
		"ids": []any{1, 2}, "club": "town fc",
		"groups": []any{"first"}, "formation": asSlice(domainMustFormation("4-2-4")), "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	meta := result["meta"].(*domainLineupResult)
	lineup := []string{}
	for _, raw := range meta.Lineup {
		if id := asObject(raw)["playerId"]; id != nil {
			lineup = append(lineup, idKey(id))
		}
	}
	if meta.Filled != 1 || len(lineup) != 1 || lineup[0] != "2" {
		t.Fatalf("lineup IDs = %v (filled %d), want only player 2", lineup, meta.Filled)
	}
	if got := asSlice(result["ignoredIds"]); len(got) != 1 || idKey(got[0]) != "1" {
		t.Fatalf("ignored IDs = %v, want loaned player [1]", got)
	}
	if got := asSlice(result["activeSquadIds"]); len(got) != 1 || idKey(got[0]) != "2" {
		t.Fatalf("active squad IDs = %v, want [2]", got)
	}
}

func TestCalculateSquadAnalysisLineupsExcludeLoanedPlayers(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "club": "Town FC", "ownerClub": "Parent FC",
				"attrs": object{"Finishing": 20.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 20.0}},
			},
			object{
				"id": 2, "club": "Town FC", "ownerClub": "Town FC",
				"attrs": object{"Finishing": 10.0},
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 10.0}},
			},
		},
	}}
	result, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "groups": []any{"first"},
		"formation": asSlice(domainMustFormation("4-2-4")), "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	primary := asObject(result["lineups"])["primary"].(*domainLineupResult)
	if primary.Filled != 1 || !assignedDomainPlayers(primary)["2"] || assignedDomainPlayers(primary)["1"] {
		t.Fatalf("primary lineup = %#v, want only player 2", primary)
	}
	hidden, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "groups": []any{"first"},
		"positions": []any{"ST"}, "threshold": 15, "hideLoan": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if size := asObject(hidden["summary"])["size"]; size != 1 {
		t.Fatalf("hidden-loan summary size = %v, want 1", size)
	}
	ids := asSlice(asObject(asObject(hidden["positions"])["ST"])["ids"])
	if len(ids) != 1 || idKey(ids[0]) != "2" {
		t.Fatalf("hidden-loan ST ids = %v, want [2]", ids)
	}
}

func TestPlayerSortSupportsMetaPositionAndBestXi(t *testing.T) {
	app := &App{domainSnapshot: object{"players": []any{
		object{"id": 1, "name": "A", "_domain": object{"metaPosition": "ST"}},
		object{"id": 2, "name": "B", "_domain": object{"metaPosition": "GK"}},
		object{"id": 3, "name": "C", "_domain": object{}},
	}}}
	ids, err := app.ApplyDomainFilters(object{
		"mode": "players", "sortKey": "meta_pos", "sortDir": 1, "filters": object{},
	})
	if err != nil || len(ids) != 3 || ids[0] != 2 || ids[1] != 1 || ids[2] != 3 {
		t.Fatalf("meta position sort = %v, %v", ids, err)
	}
	ids, err = app.ApplyDomainFilters(object{
		"mode": "players", "sortKey": "bestXi", "sortDir": -1,
		"bestXiSortRanks": object{"1": 2.0, "2": 5.0}, "filters": object{},
	})
	if err != nil || len(ids) != 3 || ids[0] != 2 || ids[1] != 1 || ids[2] != 3 {
		t.Fatalf("Best XI sort = %v, %v", ids, err)
	}
}

func TestPlayerSortAppliesSecondarySorts(t *testing.T) {
	app := &App{domainSnapshot: object{"players": []any{
		object{"id": 1, "name": "Zed", "ca": 100.0},
		object{"id": 2, "name": "Alpha", "ca": 100.0},
		object{"id": 3, "name": "Beta", "ca": 90.0},
	}}}
	ids, err := app.ApplyDomainFilters(object{
		"mode": "players", "sortKey": "ca", "sortDir": -1,
		"secondarySorts": []any{object{"key": "name", "dir": 1.0}},
		"filters":         object{},
	})
	if err != nil || len(ids) != 3 || ids[0] != 2 || ids[1] != 1 || ids[2] != 3 {
		t.Fatalf("secondary sort = %v, %v", ids, err)
	}
}

func TestCalculateSquadAnalysisSortsPositionRowsInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "name": "Zed", "posArr": []any{"ST"},
				"posProficiency": object{"ST": 18.0},
				"_domain":        object{"teamGroup": "first"},
			},
			object{
				"id": 2, "name": "Alpha", "posArr": []any{"ST"},
				"posProficiency": object{"ST": 18.0},
				"_domain":        object{"teamGroup": "first"},
			},
		},
	}}
	result, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "groups": []any{"first"},
		"positions": []any{"ST"}, "threshold": 15,
		"sort": object{"key": "name", "dir": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	rows := asSlice(asObject(asObject(result["positions"])["ST"])["ids"])
	if len(rows) != 2 || rows[0] != 2 || rows[1] != 1 {
		t.Fatalf("sorted ST IDs = %v, want [2 1]", rows)
	}
}

func TestCalculateSquadAnalysisFiltersClubInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{"id": 1, "club": "Town FC", "ca": 100.0, "_domain": object{"teamGroup": "first", "age": 20.0}},
			object{"id": 2, "club": "Rival FC", "ca": 200.0, "_domain": object{"teamGroup": "first", "age": 20.0}},
		},
	}}
	result, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "club": "town fc",
		"groups": []any{"first"}, "positions": []any{}, "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	summary := asObject(result["summary"])
	if summary["size"] != 1 || asObject(summary["ca"])["average"] != 100.0 {
		t.Fatalf("club summary = %#v, want Town FC only", summary)
	}
}

func TestCalculateSquadAnalysisFiltersBySelectedGender(t *testing.T) {
	app := &App{domainSnapshot: object{
		"meta": object{"myClub": "City", "myClubGender": 0},
		"players": []any{
			object{"id": 1, "name": "Men's player", "club": "City", "gender": 0, "teamType": 0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"age": 20.0, "teamGroup": "first"}},
			object{"id": 2, "name": "Women's player", "club": "City", "gender": 1, "teamType": 0,
				"posArr": []any{"ST"}, "posProficiency": object{"ST": 20},
				"_domain": object{"age": 21.0, "teamGroup": "first"}},
		},
	}}
	result, err := app.CalculateSquadAnalysis(object{
		"ids": []any{1, 2}, "club": "city", "gender": 1,
		"groups": []any{"first"}, "positions": []any{"ST"}, "threshold": 15,
	})
	if err != nil {
		t.Fatal(err)
	}
	ids := asSlice(result["filteredIds"])
	if len(ids) != 1 || ids[0] != 2 {
		t.Fatalf("women's analysis rows = %v, want [2]", ids)
	}
}

func TestFilterDomainClubsAppliesRangesInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"clubs": []any{
			object{
				"id": 1, "name": "United FC", "nation": "England", "div": "Premier",
				"reputation": 80.0, "balance": 150.0, "wageBudget": 100.0, "remainingWage": 30.0,
			},
			object{
				"id": 2, "name": "United Athletic", "nation": "England", "div": "League One",
				"reputation": 120.0, "balance": 250.0, "wageBudget": 100.0, "remainingWage": 10.0,
			},
			object{"id": 3, "name": "Town FC", "nation": "England", "div": "Premier", "balance": 120.0},
			object{"id": 4, "name": "Town abroad", "div": "Premier League - Spain"},
		},
	}}
	keys, err := app.FilterDomainClubs(object{
		"filters": object{
			"name": "united", "nation": "england", "division": "premier",
			"ranges": object{
				"balance":  object{"min": "100", "max": "200"},
				"wageUsed": object{"min": "60", "max": ""},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0] != "id:1" {
		t.Fatalf("club keys = %v, want [id:1]", keys)
	}
	keys, err = app.FilterDomainClubs(object{
		"filters": object{"name": "united"},
		"sortKey": "reputation", "sortDir": -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != "id:2" || keys[1] != "id:1" {
		t.Fatalf("sorted club keys = %v, want [id:2 id:1]", keys)
	}
	keys, err = app.FilterDomainClubs(object{"filters": object{"nation": "spain"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 1 || keys[0] != "id:4" {
		t.Fatalf("nation-filtered club keys = %v, want [id:4]", keys)
	}
}

func TestFilterDomainClubsSortsNaturalTextAndKeepsEmptyLast(t *testing.T) {
	app := &App{domainSnapshot: object{
		"clubs": []any{
			object{"id": 1, "name": "Club 2"},
			object{"id": 2, "name": ""},
			object{"id": 3, "name": "Club 10"},
		},
	}}
	keys, err := app.FilterDomainClubs(object{"sortKey": "name", "sortDir": 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 || keys[0] != "id:1" || keys[1] != "id:3" || keys[2] != "id:2" {
		t.Fatalf("ascending club keys = %v, want [id:1 id:3 id:2]", keys)
	}
	keys, err = app.FilterDomainClubs(object{"sortKey": "name", "sortDir": -1})
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 || keys[0] != "id:3" || keys[1] != "id:1" || keys[2] != "id:2" {
		t.Fatalf("descending club keys = %v, want [id:3 id:1 id:2]", keys)
	}
}

func TestWindowFacetsReturnsActiveDivisionsFromFinanceData(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{"div": "League A"},
			object{"div": "League B"},
			object{"div": "League C"},
		},
		"clubs": []any{
			object{"div": "League A", "transferBudget": 100.0},
			object{"div": "League B", "reputation": 9000.0},
			object{"div": "League C", "reputation": 6000.0},
		},
	}}
	facets, err := app.WindowFacets("players")
	if err != nil {
		t.Fatal(err)
	}
	divisions := asSlice(facets["divisions"])
	active := asSlice(facets["activeDivisions"])
	if len(divisions) != 3 || asObject(divisions[0])["name"] != "League B" ||
		len(active) != 1 || asObject(active[0])["name"] != "League A" {
		t.Fatalf("divisions=%v active=%v, want League B first by reputation and League A active", divisions, active)
	}
}

func TestDomainClubFacetsReturnsSortedOptionsAndActiveLeagueCounts(t *testing.T) {
	app := &App{domainSnapshot: object{
		"clubs": []any{
			object{"nation": "Wales", "div": "League B"},
			object{"nation": "England", "league": "League A"},
			object{"nation": "England", "div": "League B"},
			object{"div": "Premier League - Spain"},
		},
		"players": []any{
			object{"div": "League A"},
			object{"div": "League B"},
			object{"div": " League B "},
			object{"div": ""},
		},
	}}
	facets, err := app.DomainClubFacets()
	if err != nil {
		t.Fatal(err)
	}
	if got := facets["nations"].([]string); len(got) != 3 || got[0] != "England" || got[1] != "Spain" || got[2] != "Wales" {
		t.Fatalf("nations = %v, want [England Spain Wales]", got)
	}
	if got := facets["divisions"].([]string); len(got) != 3 || got[0] != "League A" || got[1] != "League B" || got[2] != "Premier League - Spain" {
		t.Fatalf("divisions = %v, want [League A League B Premier League - Spain]", got)
	}
	if got := facets["activeDivisions"].([]string); len(got) != 2 || got[0] != "League B" || got[1] != "League A" {
		t.Fatalf("active divisions = %v, want [League B League A]", got)
	}
}

func TestEnrichDomainClubsCalculatesWageUsedWithoutChangingSourceFields(t *testing.T) {
	dump := object{"clubs": []any{
		object{
			"id": 1, "balance": "125.5", "rep": "8000", "trainingFac": "17",
			"wageBudget": 100.0, "remainingWage": 35.0,
		},
		object{"id": 2, "wageUsed": 42.0, "wageBudget": 100.0, "remainingWage": 35.0},
	}}
	enrichDomainClubs(dump)
	clubs := asRows(dump["clubs"])
	if got := asObject(clubs[0]["_domain"])["wageUsed"]; got != 65.0 {
		t.Fatalf("derived wage used = %v, want 65", got)
	}
	if got := asObject(clubs[1]["_domain"])["wageUsed"]; got != 42.0 {
		t.Fatalf("native wage used = %v, want 42", got)
	}
	values := asObject(asObject(clubs[0]["_domain"])["columnValues"])
	if values["balance"] != 125.5 || values["reputation"] != 8000.0 || values["trainingFacilities"] != 17.0 {
		t.Fatalf("normalized club column values = %#v", values)
	}
	if clubs[0]["wageUsed"] != nil {
		t.Fatal("club source field should remain unchanged")
	}
}

func TestCalculateComparisonRowsFiltersSortsAndLimitsInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "name": "Low", "teamType": 0.0, "posArr": []any{"ST"},
				"posProficiency": object{"ST": 17.0},
				"_domain":        object{"teamGroup": "first", "metaByPosition": object{"ST": 10.0}, "metaPaByPosition": object{"ST": 12.0}},
			},
			object{
				"id": 2, "name": "High", "teamType": 0.0, "posArr": []any{"ST"},
				"posProficiency": object{"ST": 18.0},
				"_domain":        object{"teamGroup": "first", "metaByPosition": object{"ST": 19.0}, "metaPaByPosition": object{"ST": 20.0}},
			},
			object{
				"id": 3, "name": "Shortlist", "teamType": 0.0, "posArr": []any{"ST"},
				"posProficiency": object{"ST": 19.0},
				"_domain":        object{"teamGroup": "first", "metaByPosition": object{"ST": 16.0}},
			},
			object{
				"id": 4, "name": "Reserve", "teamType": 1.0, "posArr": []any{"ST"},
				"posProficiency": object{"ST": 20.0},
				"_domain":        object{"teamGroup": "res", "metaByPosition": object{"ST": 20.0}},
			},
		},
	}}
	result, err := app.CalculateComparisonRows(object{
		"groups": []any{"first"}, "positions": []any{"ST"}, "threshold": 15,
		"sources": object{
			"club":      object{"ids": []any{1, 2, 4}},
			"shortlist": object{"ids": []any{3}},
		},
		"sort": object{
			"club":      object{"key": "meta", "dir": -1},
			"shortlist": object{"key": "metapa", "dir": -1},
		},
		"limits": object{
			"club":      object{"ST": 1},
			"shortlist": object{"ST": 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	clubRows := asSlice(asObject(result["club"])["ST"])
	if len(clubRows) != 1 || clubRows[0] != 2 {
		t.Fatalf("club rows = %v, want [2] after team filtering, sorting and limit", clubRows)
	}
	shortlistRows := asSlice(asObject(result["shortlist"])["ST"])
	if len(shortlistRows) != 1 || shortlistRows[0] != 3 {
		t.Fatalf("shortlist rows = %v, want [3]", shortlistRows)
	}
}

func TestCalculateComparisonRowsSelectsClubAndShortlistInGo(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{
				"id": 1, "club": "Town FC", "posArr": []any{"ST"}, "posProficiency": object{"ST": 18.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 18.0}},
			},
			object{
				"id": 2, "club": "Town FC", "posArr": []any{"ST"}, "posProficiency": object{"ST": 18.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 17.0}},
			},
			object{
				"id": 3, "club": "Rival FC", "posArr": []any{"ST"}, "posProficiency": object{"ST": 18.0},
				"_domain": object{"teamGroup": "first", "metaByPosition": object{"ST": 16.0}},
			},
		},
	}}
	result, err := app.CalculateComparisonRows(object{
		"groups": []any{"first"}, "positions": []any{"ST"}, "threshold": 15,
		"sources": object{
			"club":      object{"ids": []any{1, 2, 3}, "club": "Town FC"},
			"shortlist": object{"ids": []any{2, 3}, "club": "Town FC"},
		},
		"sort": object{
			"club":      object{"key": "meta", "dir": -1},
			"shortlist": object{"key": "meta", "dir": -1},
		},
		"limits": object{
			"club":      object{"ST": 5},
			"shortlist": object{"ST": 5},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	clubRows := asSlice(asObject(result["club"])["ST"])
	shortlistRows := asSlice(asObject(result["shortlist"])["ST"])
	if len(clubRows) != 2 || clubRows[0] != 1 || clubRows[1] != 2 {
		t.Fatalf("club comparison IDs = %v, want [1 2]", clubRows)
	}
	if len(shortlistRows) != 1 || shortlistRows[0] != 3 {
		t.Fatalf("shortlist comparison IDs = %v, want [3]", shortlistRows)
	}
}
