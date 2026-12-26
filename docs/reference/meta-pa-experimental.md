# Archived experimental PA Meta model

Saved before restoring the legacy projection. These source files and test excerpts are inactive. They depend on the application helpers and Match Lab scoring.

- **PA Meta** estimates peak Meta at current position proficiency. Development runs through age 29 for outfield and 34 for keepers (missing age defaults to 23). Professionalism, ambition, determination and injury proneness adjust annual capacity by up to 15% combined. The target starts at 95% of the CA–PA gap, adjusted by half that modifier and capped at 100%. Distinct position groups tied at the highest proficiency contribute equally. Selecting a position changes scoring only.
  CA gains up to 90, from 90 to 120 and above 120 yield respectively 1.95, 1.75 and 1.50 total attribute points per CA for outfield, or 1.90, 1.80 and 1.60 for keepers. These approximations use population differences from one FM27 snapshot. Age and position set physical, technical and mental shares. Priority attributes receive double weight; secondary attributes receive 40%. Gains taper above 10 and stop at 20. Jumping Reach uses an estimated ceiling based on the adult 95th percentile by height, with extra room for teenagers. Existing values never decrease. Unknown and hidden attributes receive no growth. Surplus is redistributed within each category while eligible attributes have room.
  These are heuristic estimates, not FM's internal CA costs or a prediction of training outcomes. See [growth parameters](src/frontend/src/lib/growth.json) and [archived model](docs/reference/meta-pa-legacy.md).

## src/projection.go

```go
package main

import (
	_ "embed"
	"encoding/json"
	"math"
	"slices"
)

//go:embed frontend/src/lib/growth.json
var growthData []byte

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
	if err := json.Unmarshal(growthData, &growthConfig); err != nil {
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

// Mirror growth.ts. The development profile is independent of the scouting view.
func projectPlayerAttrsForPositions(player object, ageValue any, positions []string) object {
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
		out[key] = math.Min(20, math.Round(value.(float64)*100)/100)
	}
	return out
}

func addGroupGrowth(out, attrs object, group string, count, ca, pa, age, factor, height float64) {
	profile := growthConfig.Profiles[group]
	bands, technical, rateIndex := growthConfig.Outfield, growthConfig.Technical, 1
	if group == "GK" {
		bands, technical, rateIndex = growthConfig.Keeper, growthConfig.Keeping, 2
	}
	var budget [3]float64
	left := (pa - ca) * math.Min(1, .95+(factor-1)/2)
	year := age
	for _, band := range bands {
		if year > band[0] {
			continue
		}
		growth := math.Min(left, (band[0]-year+1)*band[1]*factor)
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
		if left <= 0 {
			break
		}
		year = band[0] + 1
	}
	for i, keys := range [][]string{growthConfig.Physical, technical, growthConfig.Mental} {
		if budget[i] == 0 {
			continue
		}
		weights, room, gains := make([]float64, len(keys)), make([]float64, len(keys)), make([]float64, len(keys))
		for j, key := range keys {
			v := asFloat(attrs[key])
			if v <= 0 || v >= 20 {
				continue
			}
			room[j] = 20 - v
			if key == "JumpingReach" && height >= 130 && height <= 230 {
				idx := int(clamp(math.Round((height-160)/5), 0, float64(len(growthConfig.JumpP95)-1)))
				ref := growthConfig.JumpP95[idx] + math.Max(0, 19-age)*.5
				room[j] = math.Min(20, 4+.8*math.Max(v, ref)) - v
			}
			weights[j] = math.Min(1, (20-v)/10)
			if slices.Contains(profile.Focus, key) {
				weights[j] *= 2
			} else if slices.Contains(growthConfig.Secondary, key) {
				weights[j] *= .4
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
				out[key] = asFloat(out[key]) + gains[j]/count
			}
		}
	}
}

```

## src/frontend/src/lib/growth.json

```json
{
  "positions": {
    "GK":"GK","DR":"FB","DC":"DC","DL":"FB","WBR":"WB","WBL":"WB","DM":"DM","MR":"WM","MC":"MC","ML":"WM","AMR":"AM","AMC":"AMC","AML":"AM","ST":"ST","SW":"DC"
  },
  "physical":["Acceleration","Agility","Balance","JumpingReach","Pace","Stamina","Strength"],
  "technical":["Crossing","Dribbling","Finishing","FirstTouch","Heading","LongShots","Marking","Passing","Tackling","Technique","Corners","FreeKicks","PenaltyTaking","LongThrows"],
  "keeping":["AerialReach","CommandOfArea","Communication","Handling","Kicking","OneOnOnes","Reflexes","RushingOut","Throwing","Passing","FirstTouch","Technique","Punching"],
  "mental":["Anticipation","Composure","Concentration","Decisions","OffTheBall","Positioning","Teamwork","Vision","WorkRate","Bravery","Leadership"],
  "secondary":["Corners","FreeKicks","PenaltyTaking","LongThrows","Bravery","Leadership","Punching"],
  "caRates":[[90,1.95,1.9],[120,1.75,1.8],[200,1.5,1.6]],
  "jumpP95":[6,8,9,11,12,14,16,18,19,20],
  "hidden":["Consistency","ImportantMatches","Versatility","InjuryProneness","Dirtiness"],
  "outfield":[[17,15,100,100,100],[20,12,95,100,100],[23,9,75,90,100],[25,5,40,70,90],[27,3,20,45,80],[29,1,5,25,65]],
  "keeper":[[17,12,100,100,100],[20,11,95,100,100],[23,9,85,100,100],[26,6,60,90,95],[29,4,30,70,90],[32,2,10,45,75],[34,1,0,25,55]],
  "profiles":{
    "GK":{"share":[20,50,30],"focus":["Agility","Acceleration","Balance","Reflexes","Handling","AerialReach","OneOnOnes","CommandOfArea","Positioning","Concentration","Decisions"]},
    "DC":{"share":[40,25,35],"focus":["JumpingReach","Strength","Pace","Heading","Marking","Tackling","Concentration","Positioning","Anticipation"]},
    "FB":{"share":[40,35,25],"focus":["Acceleration","Pace","Stamina","Tackling","Marking","Crossing","Positioning","WorkRate","Concentration"]},
    "WB":{"share":[40,35,25],"focus":["Acceleration","Pace","Stamina","Crossing","Dribbling","Tackling","OffTheBall","WorkRate","Teamwork"]},
    "DM":{"share":[30,30,40],"focus":["Strength","Stamina","Balance","Passing","Tackling","Marking","Positioning","Decisions","Anticipation"]},
    "MC":{"share":[25,40,35],"focus":["Stamina","Balance","Agility","Passing","FirstTouch","Technique","Vision","Decisions","Teamwork"]},
    "WM":{"share":[35,40,25],"focus":["Acceleration","Pace","Stamina","Crossing","Dribbling","Passing","WorkRate","OffTheBall","Teamwork"]},
    "AM":{"share":[35,45,20],"focus":["Acceleration","Pace","Agility","Dribbling","Crossing","Technique","OffTheBall","Anticipation","Decisions"]},
    "AMC":{"share":[25,45,30],"focus":["Acceleration","Agility","Balance","Passing","FirstTouch","Technique","Vision","OffTheBall","Decisions"]},
    "ST":{"share":[35,40,25],"focus":["Acceleration","Pace","Strength","Finishing","FirstTouch","Heading","OffTheBall","Composure","Anticipation"]}
  }
}

```

## src/frontend/src/lib/growth.ts

```ts
import config from './growth.json' with { type: 'json' };

type Group = keyof typeof config.profiles;
const positions: Record<string, string> = config.positions;
const hidden = new Set(config.hidden);

function primaryGroups(p: any): Group[] {
  const prof = p.posProficiency ?? {};
  const hasProf = Object.keys(prof).length > 0;
  let best = -1;
  const groups = new Set<Group>();
  for (const pos of hasProf ? Object.keys(prof) : p.posArr ?? []) {
    const level = hasProf ? prof[pos] : 0;
    if (!positions[pos] || level < best) continue;
    if (level > best) groups.clear();
    best = level;
    groups.add(positions[pos] as Group);
  }
  return groups.size ? [...groups].sort() : ['MC'];
}

function jumpLimit(height: number, age: number, current: number) {
  if (!(height >= 130 && height <= 230)) return 20;
  const index = Math.max(0, Math.min(config.jumpP95.length - 1, Math.round((height - 160) / 5)));
  const reference = config.jumpP95[index] + Math.max(0, 19 - age) * .5;
  return Math.min(20, 4 + .8 * Math.max(current, reference));
}

// Mirror projection.go. Each year spends only the remaining PA gap.
export function projectGrowth(p: any, age?: number | null): Record<string, number> | null {
  if (!(p.ca > 0 && p.pa > p.ca && p.pa <= 200) || !p.attrs) return null;
  const groups = primaryGroups(p);
  const out: Record<string, number> = {};
  for (const [key, value] of Object.entries<number>(p.attrs)) {
    if (!hidden.has(key) && value > 0 && value <= 20) out[key] = value;
  }
  const year = Math.max(15, Math.floor(age || 23));
  for (const group of groups) {
    const gains = groupGains(p, year, group);
    for (const [key, gain] of Object.entries(gains)) out[key] += gain / groups.length;
  }
  for (const key in out) out[key] = Math.min(20, Math.round(out[key] * 100) / 100);
  return out;
}

function groupGains(p: any, age: number, group: Group) {
  const keeper = group === 'GK';
  const profile = config.profiles[group];
  const trait = (v: number) => v > 0 && v <= 20 ? (v - 10) / 10 : 0;
  const factor = 1 + .06 * trait(p.professionalism) + .03 * trait(p.ambition)
    + .03 * trait(p.attrs.Determination) - .03 * trait(p.attrs.InjuryProneness);
  const budget = [0, 0, 0];
  let left = (p.pa - p.ca) * Math.min(1, .95 + (factor - 1) / 2);
  let year = age;
  let ca = p.ca;
  for (const [end, capacity, ...rates] of keeper ? config.keeper : config.outfield) {
    if (year > end) continue;
    const growth = Math.min(left, (end - year + 1) * capacity * factor);
    const shares = rates.map((rate, i) => rate * profile.share[i]);
    const total = shares[0] + shares[1] + shares[2];
    let points = 0;
    const target = ca + growth;
    for (const [limit, fieldRate, keeperRate] of config.caRates) {
      const part = Math.max(0, Math.min(target, limit) - ca);
      points += part * (keeper ? keeperRate : fieldRate);
      ca += part;
      if (target <= limit) break;
    }
    for (let i = 0; i < 3; i++) budget[i] += points * shares[i] / total;
    left -= growth;
    if (left <= 0) break;
    year = end + 1;
  }
  const gains: Record<string, number> = {};
  const categories = [config.physical, keeper ? config.keeping : config.technical, config.mental];
  categories.forEach((keys, i) => {
    const weights = keys.map(key => {
      const v = p.attrs[key];
      if (!(v > 0 && v < 20)) return 0;
      const priority = profile.focus.includes(key) ? 2 : config.secondary.includes(key) ? .4 : 1;
      return priority * Math.min(1, (20 - v) / 10);
    });
    let remaining = budget[i];
    while (remaining > 1e-9) {
      const total = weights.reduce((a, b) => a + b, 0);
      if (!total) break;
      const unit = remaining / total;
      remaining = 0;
      keys.forEach((key, j) => {
        if (!weights[j]) return;
        const v = p.attrs[key];
        const limit = key === 'JumpingReach' ? jumpLimit(p.height, age, v) : 20;
        const requested = (gains[key] ?? 0) + unit * weights[j];
        gains[key] = Math.min(limit - v, requested);
        if (requested > gains[key]) {
          remaining += requested - gains[key];
          weights[j] = 0;
        }
      });
    }
  });
  return gains;
}

```

## src/projection_test.go

```go
package main

import "testing"

func TestProjectedGrowthByAgeAndPosition(t *testing.T) {
	attrs := object{"Determination": 10, "InjuryProneness": 10}
	for _, keys := range [][]string{growthConfig.Physical, growthConfig.Technical, growthConfig.Keeping, growthConfig.Mental} {
		for _, key := range keys {
			attrs[key] = 10
		}
	}
	prof := object{"GK": 1, "DC": 1, "ST": 20}
	player := object{"ca": 100, "pa": 160, "posProficiency": prof, "attrs": attrs}
	project := func(age int) object {
		return projectPlayerAttrsForPositions(player, age, playerPositions(player))
	}
	young := project(17)
	if young["Pace"] != 16.12 || young["Finishing"] != 15.03 || young["Reflexes"] != 10.0 {
		t.Fatalf("unexpected striker projection: %v", young)
	}
	if project(26)["Pace"] != 10.37 || project(31)["Pace"] != 10.0 {
		t.Fatal("outfield growth should taper and stop after 29")
	}
	prof["GK"], prof["ST"] = 20, 1
	attrs["Vision"] = 0
	keeper := project(31)
	if keeper["Reflexes"] != 10.57 || keeper["Vision"] != nil || keeper["InjuryProneness"] != nil {
		t.Fatalf("unexpected keeper projection: %v", keeper)
	}
}

func TestGrowthOrderAndRedistribution(t *testing.T) {
	player := object{"ca": 100, "pa": 140, "height": 165,
		"posProficiency": object{"ST": 20, "AMR": 20, "AML": 20},
		"attrs":          object{"JumpingReach": 10, "Pace": 10, "Strength": 10, "Acceleration": 0}}
	a := projectPlayerAttrsForPositions(player, 17, []string{"ST", "AML", "AMR"})
	b := projectPlayerAttrsForPositions(player, 17, []string{"AMR", "ST"})
	if a["Pace"] != b["Pace"] || a["Strength"] != b["Strength"] || a["Acceleration"] != nil {
		t.Fatalf("tied development profiles: %v vs %v", a, b)
	}
	player["height"] = 195
	tall := projectPlayerAttrsForPositions(player, 17, []string{"ST", "AMR"})
	if asFloat(tall["JumpingReach"]) <= asFloat(a["JumpingReach"]) || asFloat(tall["Pace"]) >= asFloat(a["Pace"]) {
		t.Fatalf("expected redistribution: %v vs %v", a, tall)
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

```

## src/frontend/test/models.test.js (experimental cases)

```js
test('projection ignores unfamiliar positions, unknown attributes and the selected scoring view', () => {
  freshState();
  const p = { ...striker(1, 10), age: 17, ca: 100, pa: 160 };
  const original = m.projectAttrs(p);
  p.posProficiency = { GK: 1, ST: 20, DC: 1, AMR: 5 };
  state.metaViewPos = 'DC';
  assert.deepEqual(m.projectAttrs(p), original);
  assert.equal(original.Pace, 16.12);
  assert.equal(original.Finishing, 15.03);
  assert.equal(original.Reflexes, 10);
  p.attrs.Vision = 0;
  assert.equal(m.projectAttrs(p).Vision, undefined);
  state.metaViewPos = null;
});

test('growth capacity reflects age, personality and the longer keeper window', () => {
  freshState();
  const p = { ...striker(1, 10), age: 26, ca: 100, pa: 160 };
  const older = m.projectAttrs(p);
  assert.equal(older.Pace, 10.37);
  assert.ok(m.projectAttrs({ ...p, professionalism: 20 }).Finishing > older.Finishing);
  assert.ok(m.projectAttrs({ ...p, attrs: attrs(10, { InjuryProneness: 20 }) }).Finishing < older.Finishing);
  assert.equal(m.projectAttrs({ ...p, age: 31 }).Pace, 10);
  const keeper = m.projectAttrs({ ...p, age: 31, posArr: ['GK'] });
  assert.equal(keeper.Reflexes, 10.57);
  assert.equal(keeper.Finishing, 10);
});

test('equal primary groups blend once regardless of duplicate flanks and ordering', () => {
  freshState();
  const p = { ...striker(1, 10), age: 17 };
  const project = posProficiency => m.projectAttrs({ ...p, posProficiency });
  const both = project({ ST: 20, AML: 20, AMR: 20 });
  assert.deepEqual(both, project({ AMR: 20, ST: 20 }));
  const mean = (project({ ST: 20 }).Finishing + project({ AMR: 20 }).Finishing) / 2;
  assert.ok(Math.abs(both.Finishing - mean) < .011);
});

test('growth tapers by CA, respects height and redistributes missing or capped shares', () => {
  freshState();
  const p = { ...striker(1, 10), age: 17, ca: 60, pa: 90 };
  const project = extra => m.projectAttrs({ ...p, ...extra });
  assert.ok(project({}).Pace > project({ ca: 140, pa: 170 }).Pace);
  assert.ok(project({professionalism: 20}).Pace > project({professionalism: 1}).Pace);
  assert.ok(project({attrs: attrs(10, {Vision: 0})}).Composure > project({}).Composure);
  const short = project({ height: 165, pa: 180 });
  const tall = project({ height: 195, pa: 180 });
  assert.equal(short.Pace, 20);
  assert.equal(tall.Pace, 20);
  assert.ok(short.JumpingReach < tall.JumpingReach && short.Stamina > tall.Stamina);
  assert.ok(short.Corners > 10 && short.Corners < short.Finishing);
});

```
