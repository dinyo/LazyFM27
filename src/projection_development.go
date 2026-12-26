package main

import (
	_ "embed"
	"encoding/json"
	"math"
	"slices"
)

//go:embed frontend/src/lib/development.json
var developmentData []byte

type growthProfile struct {
	Share [3]float64
	Focus []string
}

var growthConfig struct {
	Positions                            map[string]string
	Physical, Technical, Keeping, Mental []string
	Hidden                               []string
	Secondary                            []string
	CARates                              [][3]float64
	JumpP95                              []float64
	Outfield, Keeper                     [][5]float64
	Profiles                             map[string]growthProfile
}

func init() {
	if err := json.Unmarshal(developmentData, &growthConfig); err != nil {
		panic(err)
	}
}

func growthTrait(value any) float64 {
	v, ok := domainNumber(value)
	if !ok || v <= 0 || v > 20 {
		return 0
	}
	return (v - 10) / 10
}

// Mirror development.ts. Floor only after combining all tied position groups.
func projectDevelopment(player object, ageValue any, positions []string) object {
	ca, pa := asFloat(player["ca"]), asFloat(player["pa"])
	attrs := asObject(player["attrs"])
	if ca <= 0 || pa <= ca || pa > 200 || len(attrs) == 0 {
		return nil
	}
	prof := asObject(player["posProficiency"])
	groups, best := []string{}, -1.0
	for _, pos := range positions {
		level := asFloat(prof[pos])
		g := growthConfig.Positions[pos]
		if g == "" || level < best {
			continue
		}
		if level > best {
			groups = groups[:0]
			best = level
		}
		if !slices.Contains(groups, g) {
			groups = append(groups, g)
		}
	}
	if len(groups) == 0 {
		groups = append(groups, "MC")
	}
	slices.Sort(groups)
	year := math.Floor(asFloat(ageValue))
	if year == 0 {
		year = 23
	}
	year = math.Max(15, year)
	factor := 1 + .06*growthTrait(player["professionalism"]) + .03*growthTrait(player["ambition"]) +
		.03*growthTrait(attrs["Determination"]) - .03*growthTrait(attrs["InjuryProneness"])
	out := make(object, len(attrs))
	for key, raw := range attrs {
		if v, ok := domainNumber(raw); ok && v > 0 && v <= 20 && !slices.Contains(growthConfig.Hidden, key) {
			out[key] = v
		}
	}
	for _, group := range groups {
		addGroupGrowth(out, attrs, group, float64(len(groups)), ca, pa, year, factor, asFloat(player["height"]))
	}
	for key, value := range out {
		out[key] = math.Min(20, math.Floor(value.(float64)))
	}
	return out
}

func addGroupGrowth(out, attrs object, group string, count, ca, pa, age, factor, height float64) {
	profile := growthConfig.Profiles[group]
	bands, technical, rateIndex := growthConfig.Outfield, growthConfig.Technical, 1
	if group == "GK" {
		bands, technical, rateIndex = growthConfig.Keeper, growthConfig.Keeping, 2
	}
	working := object{}
	for key, v := range attrs {
		working[key] = v
	}
	left := (pa - ca) * math.Min(1, .85+(factor-1)/2)
	year := age
	for left > 1e-9 {
		var band [5]float64
		for _, candidate := range bands {
			if year <= candidate[0] {
				band = candidate
				break
			}
		}
		if band[1] == 0 {
			break
		}
		growth := math.Min(left, band[1]*factor)
		var budget [3]float64
		var shares [3]float64
		total := 0.0
		for i := range shares {
			shares[i] = band[i+2] * profile.Share[i]
			total += shares[i]
		}
		points, target := 0.0, ca+growth
		for _, rate := range growthConfig.CARates {
			part := math.Max(0, math.Min(target, rate[0])-ca)
			points += part * rate[rateIndex]
			ca += part
			if target <= rate[0] {
				break
			}
		}
		for i := range budget {
			budget[i] += points * shares[i] / total
		}
		left -= growth
		for i, keys := range [][]string{growthConfig.Physical, technical, growthConfig.Mental} {
			if budget[i] == 0 {
				continue
			}
			weights, room, gains := make([]float64, len(keys)), make([]float64, len(keys)), make([]float64, len(keys))
			for j, key := range keys {
				v := asFloat(working[key])
				if v <= 0 || v >= 20 {
					continue
				}
				room[j] = 20 - v
				if key == "JumpingReach" && height >= 130 && height <= 230 {
					idx := int(clamp(math.Round((height-160)/5), 0, float64(len(growthConfig.JumpP95)-1)))
					ref := growthConfig.JumpP95[idx] + math.Max(0, 19-age)*.5
					room[j] = math.Min(20, 4+.8*math.Max(asFloat(attrs[key]), ref)) - v
				}
				weights[j] = math.Min(1, (20-v)/10)
				if slices.Contains(profile.Focus, key) {
					weights[j] *= 1.25
				} else if slices.Contains(growthConfig.Secondary, key) {
					weights[j] *= .65
				}
			}
			for remaining := budget[i]; remaining > 1e-9; {
				total := 0.0
				for _, w := range weights {
					total += w
				}
				if total == 0 {
					break
				}
				unit := remaining / total
				remaining = 0
				for j, w := range weights {
					requested := gains[j] + unit*w
					gains[j] = math.Min(room[j], requested)
					if requested > gains[j] {
						remaining += requested - gains[j]
						weights[j] = 0
					}
				}
			}
			for j, key := range keys {
				if gains[j] > 0 {
					working[key] = asFloat(working[key]) + gains[j]
				}
			}
		}
		year++
	}
	for key, value := range working {
		if _, ok := out[key]; ok {
			out[key] = asFloat(out[key]) + (asFloat(value)-asFloat(attrs[key]))/count
		}
	}
}
