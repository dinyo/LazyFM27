package main

import "testing"

func TestProjectionChoice(t *testing.T) {
	attrs := object{"Determination": 10, "InjuryProneness": 10}
	for _, keys := range [][]string{growthConfig.Physical, growthConfig.Technical, growthConfig.Mental} {
		for _, key := range keys {
			attrs[key] = 10
		}
	}
	p := object{"ca": 100, "pa": 160, "attrs": attrs}
	data := object{"baseline": 8, "position_weights": object{"ST": object{"Pace": 12}}}
	for _, mode := range []string{"", "new", "legacy"} {
		data["projection_mode"] = mode
		preset, err := compileMetaPreset(data)
		if err != nil {
			t.Fatal(err)
		}
		result := preset.projectAttributes(p, 17, []string{"ST"})
		if mode == "legacy" {
			if result["Pace"] != 13.0 { // 10 + (15.0 - 12.4), rounded to nearest
				t.Fatalf("legacy Pace: %v", result["Pace"])
			}
		} else if result["Leadership"] != 11.0 || result["Pace"] != 13.0 {
			t.Fatalf("expected floored development attributes: %v", result)
		}
	}
}

func TestLegacyProjection(t *testing.T) {
	p := object{"ca": 80, "pa": 170, "attrs": object{"Pace": 10, "Finishing": 10, "Vision": 0}}
	young := projectPlayerAttrsForPositions(p, 18, []string{"ST"})
	older := projectPlayerAttrsForPositions(p, 31, []string{"ST"})
	if young["Pace"] != 14.0 || older["Pace"] != 10.0 || young["Finishing"] != older["Finishing"] || young["Vision"] != nil {
		t.Fatalf("unexpected projection: %v vs %v", young, older)
	}
}

func TestSpeedInteraction(t *testing.T) {
	s := object{"from": 8, "to": 20, "points": 4}
	if synergyPoints(s, 14, 14) != 2 {
		t.Fatal("legacy synergy changed")
	}
	s["blendProduct"] = true
	if synergyPoints(s, 14, 14) != 1.5 || synergyPoints(s, 20, 14) != 2 {
		t.Fatal("expected blended speed interaction")
	}
}
