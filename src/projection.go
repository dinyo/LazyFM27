package main

import (
	_ "embed"
	"encoding/json"
	"math"
)

//go:embed frontend/src/lib/growth.json
var growthData []byte
var growthProfiles map[string]map[string][]float64

func init() {
	if err := json.Unmarshal(growthData, &growthProfiles); err != nil {
		panic(err)
	}
}

var projectionGroupByPosition = map[string]string{
	"GK": "GK", "SW": "DC", "DC": "DC", "DL": "FB", "DR": "FB",
	"WBL": "FB", "WBR": "FB", "DM": "DM", "MC": "MC",
	"ML": "W", "MR": "W", "AML": "W", "AMR": "W", "AMC": "AMC", "ST": "ST",
}

var physicalProjectionAttrs = map[string]bool{
	"Acceleration": true, "Agility": true, "Balance": true, "JumpingReach": true,
	"NaturalFitness": true, "Pace": true, "Stamina": true, "Strength": true,
}

var hiddenProjectionAttrs = map[string]bool{
	"Consistency": true, "ImportantMatches": true, "Versatility": true,
	"InjuryProneness": true, "Dirtiness": true,
}

func (preset *metaPreset) projectAttributes(player object, age any, positions []string) object {
	if preset.legacyProjection {
		return projectPlayerAttrsForPositions(player, age, positions)
	}
	return projectDevelopment(player, age, positions)
}

func projectPlayerAttrsForPositions(player object, ageValue any, positions []string) object {
	ca, hasCA := domainNumber(player["ca"])
	pa, hasPA := domainNumber(player["pa"])
	attrs := asObject(player["attrs"])
	if !hasCA || !hasPA || pa <= ca || len(attrs) == 0 {
		return nil
	}
	groups := []string{}
	seen := map[string]bool{}
	for _, position := range positions {
		group := projectionGroupByPosition[position]
		if group != "" && growthProfiles[group] != nil && !seen[group] {
			groups = append(groups, group)
			seen[group] = true
		}
	}
	if len(groups) == 0 {
		groups = []string{"ALL"}
	}
	var age *float64
	if ageNumber, ok := domainNumber(ageValue); ok {
		age = &ageNumber
	}
	physicalFactor := 1.0
	if age != nil {
		switch {
		case *age <= 23:
			physicalFactor = 1
		case *age <= 26:
			physicalFactor = 0.55
		case *age <= 29:
			physicalFactor = 0.3
		case *age <= 32:
			physicalFactor = 0.12
		case *age > 32:
			physicalFactor = 0.05
		}
	}
	out := object{}
	for attr, rawValue := range attrs {
		value, ok := domainNumber(rawValue)
		if !ok || value <= 0 || hiddenProjectionAttrs[attr] {
			continue
		}
		delta, count := 0.0, 0
		for _, group := range groups {
			profile := growthProfiles[group][attr]
			if len(profile) != 4 {
				continue
			}
			delta += math.Max(0, normalizeProjection(profile, pa)-normalizeProjection(profile, ca))
			count++
		}
		if count > 0 {
			delta /= float64(count)
		} else {
			delta = 0
		}
		if physicalProjectionAttrs[attr] {
			delta *= physicalFactor
		}
		out[attr] = math.Min(20, math.Floor(value+delta+0.5))
	}
	return out
}

func normalizeProjection(profile []float64, ca float64) float64 {
	anchors := []float64{80, 110, 140, 170}
	if ca <= anchors[0] {
		return profile[0] - (anchors[0]-ca)*(profile[1]-profile[0])/30
	}
	if ca >= anchors[3] {
		return profile[3] + (ca-anchors[3])*(profile[3]-profile[2])/30
	}
	for i := 1; i < len(anchors); i++ {
		if ca <= anchors[i] {
			return profile[i-1] + (profile[i]-profile[i-1])*(ca-anchors[i-1])/30
		}
	}
	return profile[3]
}
