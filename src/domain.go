package main

import (
	"embed"
	"encoding/json"
	"errors"
	"math"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed domain_data.json
var domainDataFile embed.FS

const syntheticValueSource = "fm27-guide-value-234"

var metaGroupByPosition = map[string]string{
	"GK": "GK", "DC": "DC", "DL": "FB", "DR": "FB", "WBL": "FB",
	"WBR": "FB", "DM": "DM", "MC": "MC", "ML": "WM", "MR": "WM",
	"AML": "AM", "AMR": "AM", "AMC": "AM", "ST": "ST",
}

var playerPositionOrder = []string{
	"GK", "DR", "DC", "DL", "WBR", "WBL", "DM", "MR", "MC", "ML", "AMR", "AMC", "AML", "ST",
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

type metaSegment struct {
	from  float64
	to    float64
	coeff float64
}

type metaPreset struct {
	ignoreZero       bool
	baseline         float64
	profBaseline     float64
	coefficients     map[string]map[string][]metaSegment
	profCoefficients map[string][]metaSegment
	synergies        map[string][]map[string]any
	playerFields     map[string]string
	scoreAttributes  map[string]map[string]bool
}

type domainRole struct {
	ID   string   `json:"id"`
	Pos  []string `json:"pos"`
	Key  []string `json:"key"`
	Pref []string `json:"pref"`
}

type domainConstants struct {
	Roles          []domainRole                    `json:"roles"`
	RoleLabels     map[string]string               `json:"roleLabels"`
	Projection     map[string]map[string][]float64 `json:"projection"`
	Nations        map[string][]any                `json:"nations"`
	Formations     map[string][]domainSlot         `json:"formations"`
	FormationOrder []string                        `json:"formationOrder"`
}

var (
	constantsOnce sync.Once
	constants     domainConstants
	constantsErr  error
	euNationIDs   map[float64]bool
	euNationNames map[string]bool
)

func loadDomainConstants() (*domainConstants, error) {
	constantsOnce.Do(func() {
		data, err := domainDataFile.ReadFile("domain_data.json")
		if err != nil {
			constantsErr = err
			return
		}
		constantsErr = json.Unmarshal(data, &constants)
		if constantsErr != nil {
			return
		}
		euNationIDs = make(map[float64]bool)
		euNationNames = make(map[string]bool)
		for id, details := range constants.Nations {
			if len(details) < 2 || asFloat(details[1]) != 1 {
				continue
			}
			if numericID, err := strconv.ParseFloat(id, 64); err == nil {
				euNationIDs[numericID] = true
			}
			euNationNames[strings.ToLower(stringValue(details[0]))] = true
		}
	})
	return &constants, constantsErr
}

func (a *App) SetDomainPreset(data object) (object, error) {
	preset, err := compileMetaPreset(data)
	if err != nil {
		return nil, err
	}
	if _, err := loadDomainConstants(); err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.domainPreset = preset
	updates := object{}
	if a.domainSnapshot != nil {
		meta := asObject(a.domainSnapshot["meta"])
		enrichment := newDomainEnrichmentContext(meta)
		players := asRows(a.domainSnapshot["players"])
		staffRows := asRows(a.domainSnapshot["staff"])
		enrichment.cacheExpirations(players, staffRows)
		for _, player := range players {
			oldDomain := asObject(player["_domain"])
			growth, before := oldDomain["growth"], oldDomain["valueBefore"]
			detailsReady := oldDomain["detailsReady"] == true
			enrichPlayerWithContext(player, preset, enrichment)
			domain := asObject(player["_domain"])
			domain["growth"], domain["valueBefore"] = growth, before
			if detailsReady {
				populatePlayerDetails(player, preset, domain)
			}
			updates[idKey(player["id"])] = metaDomainPatch(domain)
		}
		for _, staff := range staffRows {
			enrichStaffWithContext(staff, enrichment)
		}
	}
	a.mu.Unlock()
	return updates, nil
}

// loadSnapshot reads and adapts the local snapshot in Go. The on-disk snapshot
// remains unchanged; normalized fields are only added to the in-memory result.
func (a *App) loadSnapshot(data object) ([]byte, error) {
	var requestedPreset *metaPreset
	var err error
	if len(data) > 0 {
		requestedPreset, err = compileMetaPreset(data)
		if err != nil {
			return nil, err
		}
	}
	a.mu.Lock()
	path := a.dataDir + string(os.PathSeparator) + "dump.json"
	revision := a.dumpRevision
	preset := a.domainPreset
	if requestedPreset != nil {
		preset = requestedPreset
		a.domainPreset = requestedPreset
	}
	a.mu.Unlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var dump object
	if err := json.Unmarshal(raw, &dump); err != nil {
		return nil, errors.New("the saved snapshot is not valid JSON")
	}
	if dump["complete"] != true {
		return nil, errors.New("the dump is incomplete. Try again in a moment.")
	}
	meta := asObject(dump["meta"])
	if meta == nil || !truthy(meta["generated"]) {
		return nil, errors.New("the dump is incomplete. Try again in a moment.")
	}

	adaptScoutDump(dump)
	meta = asObject(dump["meta"])
	enrichDomainClubs(dump)
	for _, key := range []string{"players", "staff", "clubs"} {
		if _, ok := dump[key].([]any); !ok {
			dump[key] = []any{}
		}
	}
	if preset != nil {
		enrichment := newDomainEnrichmentContext(meta)
		players := asRows(dump["players"])
		staffRows := asRows(dump["staff"])
		enrichment.cacheExpirations(players, staffRows)
		enrichDomainRows(players, func(player object) {
			enrichPlayerWithContext(player, preset, enrichment)
		})
		enrichDomainRows(staffRows, func(staff object) {
			enrichStaffWithContext(staff, enrichment)
		})
	}
	a.mu.Lock()
	if revision != a.dumpRevision {
		a.mu.Unlock()
		return nil, errors.New("the dump changed while loading; reload the dump")
	}
	a.mu.Unlock()
	encoded, err := encodeSnapshot(dump)
	if err != nil {
		return nil, err
	}
	playersByID := make(map[string]object)
	for _, player := range asRows(dump["players"]) {
		playersByID[idKey(player["id"])] = player
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if revision != a.dumpRevision {
		return nil, errors.New("the dump changed while loading; reload the dump")
	}
	a.domainSnapshot = dump
	a.domainPlayers = playersByID
	a.domainHistory = nil
	return encoded, nil
}

func enrichDomainRows(rows []object, enrich func(object)) {
	workers := runtime.GOMAXPROCS(0)
	if len(rows) < 512 || workers < 2 {
		for _, row := range rows {
			enrich(row)
		}
		return
	}
	workers = min(workers, len(rows))
	chunkSize := (len(rows) + workers - 1) / workers
	var wait sync.WaitGroup
	for start := 0; start < len(rows); start += chunkSize {
		end := min(start+chunkSize, len(rows))
		wait.Add(1)
		go func(chunk []object) {
			defer wait.Done()
			for _, row := range chunk {
				enrich(row)
			}
		}(rows[start:end])
	}
	wait.Wait()
}

func (a *App) PlayerDomainDetails(ids []any) (object, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	preset := a.domainPreset
	if preset == nil {
		return object{}, nil
	}
	wanted := map[string]bool{}
	for _, id := range ids {
		wanted[idKey(id)] = true
	}
	results := object{}
	if a.domainPlayers == nil {
		a.domainPlayers = make(map[string]object)
		for _, player := range asRows(a.domainSnapshot["players"]) {
			a.domainPlayers[idKey(player["id"])] = player
		}
	}
	for id := range wanted {
		player := a.domainPlayers[id]
		if player == nil {
			continue
		}
		domain := asObject(player["_domain"])
		if domain["detailsReady"] != true {
			populatePlayerDetails(player, preset, domain)
		}
		results[id] = playerDetailsPatch(domain)
	}
	return results, nil
}

func (a *App) SetDomainHistory(data object) (object, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	history := asObject(data["map"])
	a.domainHistory = history
	enabled := data["enabled"] == true
	updates := object{}
	for _, player := range asRows(a.domainSnapshot["players"]) {
		id := idKey(player["id"])
		point := asSlice(history[id])
		domain := asObject(player["_domain"])
		if domain == nil {
			domain = object{}
			player["_domain"] = domain
		}
		var growth any
		if enabled && len(point) > 0 && point[0] != nil {
			baseline, ok := domainNumber(point[0])
			if ok && baseline >= 40 {
				growth = asFloat(player["ca"]) - baseline
			}
		}
		var before any
		if len(point) > 2 {
			if value, ok := domainNumber(point[2]); ok {
				before = value
			}
		}
		if before == nil {
			if value, ok := domainNumber(player["value"]); ok {
				before = value
			}
		}
		domain["growth"] = growth
		domain["valueBefore"] = before
		updates[id] = object{"growth": growth, "valueBefore": before}
	}
	return updates, nil
}

func metaDomainPatch(domain object) object {
	keys := []string{
		"meta", "metaPosition", "metaGroup", "metaGroupByPosition", "metaByPosition", "metaPa", "metaPaGroup", "metaPaByPosition",
	}
	patch := object{}
	for _, key := range keys {
		patch[key] = domain[key]
	}
	if domain["detailsReady"] == true {
		for key, value := range playerDetailsPatch(domain) {
			patch[key] = value
		}
	}
	return patch
}

func playerDetailsPatch(domain object) object {
	keys := []string{
		"detailsReady", "projectedAttrs", "roleScores", "bestRoles",
		"metaRawByPosition", "metaPositionRows", "metaPaPositionRows", "attributeContributions",
		"projectedAttributeContributions", "synergyByGroup",
	}
	patch := object{}
	for _, key := range keys {
		patch[key] = domain[key]
	}
	return patch
}

func adaptScoutDump(dump object) {
	players := asRows(dump["players"])
	staff := asRows(dump["staff"])
	meta := asObject(dump["meta"])

	for _, player := range players {
		if _, exists := player["posProficiency"]; !exists {
			posArr, hasPositions := player["posArr"].([]any)
			posNat, hasValues := player["posNat"].([]any)
			if hasPositions && hasValues && len(posNat) > 0 {
				proficiency := map[string]any{}
				valid := true
				for _, value := range posNat {
					if _, ok := domainNumber(value); !ok {
						valid = false
						break
					}
				}
				if valid {
					for i := 0; i < len(posArr) && i < len(posNat); i++ {
						position := stringValue(posArr[i])
						value, _ := domainNumber(posNat[i])
						if position != "" && value > 0 {
							proficiency[position] = value
						}
					}
					player["posProficiency"] = proficiency
				}
			}
		}
		if _, exists := player["fee"]; !exists && player["listed"] == true {
			if price, ok := domainNumber(player["askingPrice"]); ok && price > 0 {
				player["fee"] = price
			}
		}
	}
	for _, person := range staff {
		_, hasPreferredFamily := person["preferredJobFamily"]
		if !hasPreferredFamily && person["prefJob"] != nil {
			values := asSlice(person["prefJob"])
			if values == nil {
				values = []any{person["prefJob"]}
			}
			seen := map[int]bool{}
			ids := []any{}
			for _, value := range values {
				id, ok := domainNumber(value)
				if !ok || id != math.Trunc(id) || id < 0 || id >= 15 || seen[int(id)] {
					continue
				}
				seen[int(id)] = true
				ids = append(ids, int(id))
			}
			person["preferredJobFamily"] = ids
		}
		_, hasJobInterests := person["jobInterests"]
		if !hasJobInterests {
			if values, ok := person["jobPrefs"].([]any); ok {
				interests := map[string]any{}
				for i, value := range values {
					if i >= len(staffJobFamilies) {
						break
					}
					if score, ok := domainNumber(value); ok && score > 0 {
						interests[staffJobFamilies[i]] = score
					}
				}
				person["jobInterests"] = interests
			}
		}
	}

	clubs, ok := dump["clubs"].([]any)
	if ok && len(clubs) > 0 {
		return
	}
	dump["meta"] = meta
	meta["playerValueSource"] = syntheticValueSource
	catalog := []any{}
	byName := map[string]object{}
	addClub := func(name, division string, reputation float64) object {
		if name == "" {
			return nil
		}
		club := byName[name]
		if club == nil {
			club = object{
				"id": len(catalog) + 1, "name": name, "shortName": name,
				"nation": nil, "div": nil, "divisionId": nil, "reputation": 0,
				"transferBudget": nil, "remainingTransfer": nil, "wageBudget": nil,
				"wageUsed": nil, "remainingWage": nil, "balance": nil,
				"trainingFacilities": nil, "youthTrainingFacilities": nil,
				"youthRecruitment": nil, "juniorCoaching": nil, "_fm27Synthetic": true,
			}
			byName[name] = club
			catalog = append(catalog, club)
		}
		if division != "" && club["div"] == nil {
			club["div"] = division
		}
		if reputation > asFloat(club["reputation"]) {
			club["reputation"] = reputation
		}
		return club
	}
	for _, player := range players {
		addClub(stringValue(player["club"]), stringValue(player["div"]), asFloat(player["clubRep"]))
		addClub(stringValue(player["ownerClub"]), stringValue(player["div"]), asFloat(player["clubRep"]))
		player["clubId"] = clubID(byName[stringValue(player["club"])])
		player["ownerClubId"] = clubID(byName[stringValue(player["ownerClub"])])
		player["divisionId"] = nil
		player["nationalTeamId"] = nil
		if _, exists := player["playingTimeHappiness"]; !exists {
			player["playingTimeHappiness"] = nil
		}
		if _, exists := player["playingTimeHappinessStatus"]; !exists {
			player["playingTimeHappinessStatus"] = "unavailable"
		}
		if _, exists := player["playingTimeHappinessSource"]; !exists {
			player["playingTimeHappinessSource"] = nil
		}
	}
	for _, person := range staff {
		if person["preferredJobId"] == nil {
			person["preferredJobId"] = nil
		}
		if person["preferredJobFamily"] == nil {
			person["preferredJobFamily"] = nil
		}
		if person["jobInterests"] == nil {
			person["jobInterests"] = nil
		}
		if person["nationalTeamId"] == nil {
			person["nationalTeamId"] = nil
		}
	}
	meta["myClubId"] = clubID(byName[stringValue(meta["myClub"])])
	dump["clubs"] = catalog
}

func clubID(club object) any {
	if club == nil {
		return nil
	}
	return club["id"]
}

func domainPlayerMatchesClub(player object, club string, meta object) bool {
	wanted := strings.ToLower(strings.TrimSpace(club))
	if wanted == foldDomain(stringValue(meta["myClub"])) && meta["myClubGender"] != nil &&
		asFloat(player["gender"]) != asFloat(meta["myClubGender"]) {
		return false
	}
	return wanted != "" && (foldDomain(stringValue(player["club"])) == wanted ||
		foldDomain(stringValue(player["ownerClub"])) == wanted)
}

func domainMetaForGender(meta object, rawGender any) object {
	if rawGender == nil || rawGender == "" {
		return meta
	}
	gender, ok := domainNumber(rawGender)
	if !ok {
		switch strings.ToLower(strings.TrimSpace(stringValue(rawGender))) {
		case "men", "m":
			gender = 0
		case "women", "v":
			gender = 1
		default:
			return meta
		}
	}
	copy := object{}
	for key, value := range meta {
		copy[key] = value
	}
	copy["myClubGender"] = gender
	return copy
}

func domainGenderMatches(player object, rawGender any) bool {
	if rawGender == nil || rawGender == "" {
		return true
	}
	gender, ok := domainNumber(rawGender)
	if !ok {
		switch strings.ToLower(strings.TrimSpace(stringValue(rawGender))) {
		case "men", "m":
			gender = 0
		case "women", "v":
			gender = 1
		default:
			return true
		}
	}
	return asFloat(player["gender"]) == gender
}

var staffJobFamilies = []string{
	"Manager", "Assistant manager", "Coach", "Physio", "Scout",
	"Goalkeeping coach", "Fitness coach", "Set Piece Coach", "Board",
	"Director of football", "Head of youth development", "Loan manager",
	"Analyst", "Sports scientist", "Technical director",
}

type domainEnrichmentContext struct {
	referenceYear    float64
	referenceDoy     float64
	gameNow          time.Time
	expirationMonths map[string]any
}

// Cache values derived from snapshot metadata before enriching rows in parallel.
func newDomainEnrichmentContext(meta object) domainEnrichmentContext {
	date, dateErr := time.Parse("2006-01-02", stringValue(meta["gameDate"]))
	now := time.Now()
	if dateErr != nil {
		date = now
	}

	referenceYear, ok := domainNumber(meta["gameYear"])
	if !ok {
		referenceYear = float64(date.Year())
	}
	referenceDoy := 183.0
	if dateErr == nil {
		referenceDoy = float64(date.YearDay())
	}

	return domainEnrichmentContext{
		referenceYear: referenceYear,
		referenceDoy:  referenceDoy,
		gameNow:       time.Date(int(referenceYear), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC),
	}
}

func (context *domainEnrichmentContext) cacheExpirations(groups ...[]object) {
	context.expirationMonths = make(map[string]any)
	for _, rows := range groups {
		for _, row := range rows {
			expires := stringValue(row["expires"])
			if _, cached := context.expirationMonths[expires]; cached {
				continue
			}
			expiration, err := time.Parse("2006-01-02", expires)
			if err != nil {
				context.expirationMonths[expires] = nil
				continue
			}
			context.expirationMonths[expires] = expiration.Sub(context.gameNow).Hours() / 24 / 30.44
		}
	}
}

func (preset *metaPreset) positionGroup(pos string) string {
	if pos == "AMC" && preset.coefficients["AMC"] != nil {
		return "AMC"
	}
	if (pos == "WBL" || pos == "WBR") && preset.coefficients["WB"] != nil {
		return "WB"
	}
	return metaGroupByPosition[pos]
}

func enrichPlayer(player object, preset *metaPreset, meta object) {
	enrichPlayerWithContext(player, preset, newDomainEnrichmentContext(meta))
}

func enrichPlayerWithContext(player object, preset *metaPreset, context domainEnrichmentContext) {
	age := playerAgeWithContext(player, context)
	free := isFreePlayer(player)
	group := playerTeamGroup(player)
	metaByPosition := map[string]float64{}
	metaGroup := map[string]string{}
	metaPaByPosition := map[string]float64{}
	positions := playerPositions(player)
	projection := projectPlayerAttrsForScoring(player, age, positions, preset)
	attrs := asObject(player["attrs"])
	type groupScores struct {
		base, projected float64
		ok, projectedOK bool
	}
	scoresByGroup := make(map[string]groupScores)
	for _, pos := range positions {
		groupName := preset.positionGroup(pos)
		if groupName == "" {
			continue
		}
		if _, cached := scoresByGroup[groupName]; cached {
			continue
		}
		base, ok := scoreForGroupBase(player, attrs, preset, groupName)
		groupScore := groupScores{base: base, ok: ok}
		if projection != nil {
			groupScore.projected, groupScore.projectedOK =
				scoreForGroupBase(player, projection, preset, groupName)
		}
		scoresByGroup[groupName] = groupScore
	}
	proficiency := asObject(player["posProficiency"])
	for _, pos := range positions {
		groupName := preset.positionGroup(pos)
		if groupName == "" {
			continue
		}
		groupScore := scoresByGroup[groupName]
		score := groupScore.base
		prof, hasProficiency := domainNumber(proficiency[pos])
		if hasProficiency {
			score += proficiencyContribution(prof, preset.profBaseline, preset.profCoefficients[groupName])
		}
		if groupScore.ok {
			metaByPosition[pos] = score
			metaGroup[pos] = groupName
		}
		if projection != nil {
			if groupScore.projectedOK {
				paScore := groupScore.projected
				if hasProficiency {
					paScore += proficiencyContribution(prof, preset.profBaseline, preset.profCoefficients[groupName])
				}
				metaPaByPosition[pos] = math.Max(score, paScore)
			} else if groupScore.ok {
				metaPaByPosition[pos] = score
			}
		} else if groupScore.ok {
			metaPaByPosition[pos] = score
		}
	}
	// Keep every position available for manual selection. Only the default
	// columns prioritize proficiency, breaking ties by their own score.
	preferred := func(scores map[string]float64) (any, any, string) {
		bestPos := ""
		var bestProf, bestScore float64
		for _, pos := range positions {
			score, ok := scores[pos]
			if !ok {
				continue
			}
			prof := asFloat(proficiency[pos])
			if bestPos == "" || prof > bestProf || (prof == bestProf && score > bestScore) {
				bestPos, bestProf, bestScore = pos, prof, score
			}
		}
		if bestPos == "" {
			return nil, nil, ""
		}
		return bestScore, metaGroup[bestPos], bestPos
	}
	best, bestGroup, bestPos := preferred(metaByPosition)
	bestPa, bestPaGroup, _ := preferred(metaPaByPosition)
	nationLabel := playerNationLabel(player)
	player["_domain"] = object{
		"age": age, "free": free, "teamGroup": group,
		"metaByPosition": metaByPosition, "metaGroupByPosition": metaGroup,
		"meta": best, "metaPosition": bestPos, "metaGroup": bestGroup, "metaPaByPosition": metaPaByPosition,
		"metaPa": bestPa, "metaPaGroup": bestPaGroup,
		"eu": isEuPlayer(player), "clubLabel": playerClubLabel(player),
		"nationLabel": nationLabel,
		"statusFlags": playerStatusFlags(player, free),
		"monthsUntil": monthsUntilWithContext(player["expires"], context),
	}
}

func populatePlayerDetails(player object, preset *metaPreset, domain object) {
	age := domain["age"]
	positions := playerPositions(player)
	projection := projectPlayerAttrsForPositions(player, age, positions)
	roles, bestRoles := scorePlayerRoles(player)
	rawScores := object{}
	rows := []any{}
	paRows := []any{}
	for _, pos := range positions {
		group := preset.positionGroup(pos)
		if group == "" {
			continue
		}
		raw, ok := scoreForGroupBase(player, asObject(player["attrs"]), preset, group)
		effective, scored := domainNumber(asObject(domain["metaByPosition"])[pos])
		if !ok || !scored {
			continue
		}
		rawScores[pos] = raw
		var proficiency any
		if value, valid := domainNumber(asObject(player["posProficiency"])[pos]); valid {
			proficiency = value
		}
		rows = append(rows, object{
			"pos": pos, "group": group, "label": group,
			"prof": proficiency, "meta": raw, "effectiveMeta": effective,
		})
		if projection != nil {
			projectedScore, projectedOK := scoreForGroupWithAttrs(player, projection, preset, group, pos)
			if projectedOK {
				projectedRaw, _ := scoreForGroupBase(player, projection, preset, group)
				paRows = append(paRows, object{
					"pos": pos, "group": group, "label": group,
					"meta": projectedRaw, "effectiveMeta": math.Max(effective, projectedScore),
				})
			}
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return asFloat(asObject(rows[i])["effectiveMeta"]) > asFloat(asObject(rows[j])["effectiveMeta"])
	})
	sort.SliceStable(paRows, func(i, j int) bool {
		return asFloat(asObject(paRows[i])["effectiveMeta"]) > asFloat(asObject(paRows[j])["effectiveMeta"])
	})
	attributeContributions := object{}
	projectedContributions := object{}
	synergyByGroup := object{}
	for group := range preset.coefficients {
		attributeContributions[group] = attributeContributionsFor(player, asObject(player["attrs"]), preset, group)
		projectedContributions[group] = attributeContributionsFor(player, projection, preset, group)
		synergyByGroup[group] = synergyContribution(player, asObject(player["attrs"]), preset, group)
	}
	domain["detailsReady"] = true
	domain["projectedAttrs"] = projection
	domain["roleScores"] = roles
	domain["bestRoles"] = bestRoles
	domain["metaRawByPosition"] = rawScores
	domain["metaPositionRows"] = rows
	domain["metaPaPositionRows"] = paRows
	domain["attributeContributions"] = attributeContributions
	domain["projectedAttributeContributions"] = projectedContributions
	domain["synergyByGroup"] = synergyByGroup
}

func synergyContribution(player, attrs object, preset *metaPreset, group string) float64 {
	total := 0.0
	for _, synergy := range preset.synergies[group] {
		keys := asSlice(synergy["attributes"])
		if len(keys) != 2 {
			continue
		}
		value := func(attr string) (float64, bool) {
			if attr == "Pressure" {
				n, ok := domainNumber(player["pressure"])
				return n, ok && n > 0
			}
			if source, exists := preset.playerFields[attr]; exists {
				n, ok := domainNumber(player[source])
				return n, ok && n > 0 && n <= 20
			}
			n, ok := domainNumber(attrs[attr])
			return n, ok
		}
		first, ok1 := value(stringValue(keys[0]))
		second, ok2 := value(stringValue(keys[1]))
		if !ok1 || !ok2 {
			continue
		}
		from, ok := domainNumber(synergy["from"])
		if !ok {
			from = 12
		}
		to, ok := domainNumber(synergy["to"])
		if !ok {
			to = 16
		}
		points, _ := domainNumber(synergy["points"])
		if to > from && points > 0 {
			total += points * math.Min(clamp((first-from)/(to-from), 0, 1), clamp((second-from)/(to-from), 0, 1))
		}
	}
	return total
}

func enrichStaff(staff, meta object) {
	enrichStaffWithContext(staff, newDomainEnrichmentContext(meta))
}

func enrichStaffWithContext(staff object, context domainEnrichmentContext) {
	stars := map[string]any{}
	for _, category := range trainingCategories {
		stars[category.key] = staffTrainingStars(staff, category)
	}
	free := isFreePlayer(staff)
	staff["_domain"] = object{
		"trainingStars": stars,
		"recruitable":   recruitableStaff(staff),
		"roleKeys":      staffRoleKeys(staff),
		"age":           playerAgeWithContext(staff, context),
		"free":          free,
		"eu":            isEuPlayer(staff),
		"clubLabel":     playerClubLabel(staff),
		"nationLabel":   playerNationLabel(staff),
		"statusFlags":   playerStatusFlags(staff, free),
		"monthsUntil":   monthsUntilWithContext(staff["expires"], context),
	}
}

type trainingCategory struct {
	key       string
	main      string
	secondary string
	single    bool
}

var trainingCategories = []trainingCategory{
	{"coachAttTac", "attacking", "tactical", false},
	{"coachAttTech", "attacking", "technical", false},
	{"coachDefTac", "defending", "tactical", false},
	{"coachDefTech", "defending", "technical", false},
	{"coachPossTac", "possession", "tactical", false},
	{"coachPossTech", "possession", "technical", false},
	{"coachFitStrength", "fitness", "", true},
	{"coachFitQuickness", "fitness", "", true},
	{"coachGkStop", "gkShotStopping", "", true},
	{"coachGkHandleDist", "gkHandling", "gkDistribution", false},
	{"coachSetPieces", "setPieces", "tacticalKnowledge", false},
}

var trainingAttributeNames = map[string][]string{
	"attacking": {"Attacking", "Aanvallen"}, "defending": {"Defending", "Verdedigen"},
	"fitness": {"Fitness", "Fitheid"}, "possession": {"Mental", "BallControl", "Possession", "Balbezit"},
	"technical": {"Technical", "Technisch"}, "tactical": {"Tactical", "Tactisch"},
	"setPieces":         {"SetPieces", "Set Pieces", "Standaardsituaties"},
	"tacticalKnowledge": {"TacticalKnowledge", "Tactical Knowledge", "Tactische_kennis"},
	"determination":     {"Determination", "Vastberadenheid"},
	"discipline":        {"LevelOfDiscipline", "Level of Discipline", "Discipline"},
	"motivating":        {"Motivating", "Motiveren"},
	"gkDistribution":    {"GKDistribution", "KV_distributie"},
	"gkHandling":        {"GKHandling", "KV_vangen"},
	"gkShotStopping":    {"GKShotStopping", "KV_reflexen"},
}

func staffTrainingStars(staff object, category trainingCategory) any {
	attrs := asObject(staff["staffAttrs"])
	if attrs == nil {
		return nil
	}
	main := firstPositive(attrs, trainingAttributeNames[category.main])
	determination := firstPositive(attrs, trainingAttributeNames["determination"])
	discipline := firstPositive(attrs, trainingAttributeNames["discipline"])
	motivating := firstPositive(attrs, trainingAttributeNames["motivating"])
	if main == nil || determination == nil || discipline == nil || motivating == nil {
		return nil
	}
	secondary := 0.0
	if category.secondary != "" {
		value := firstPositive(attrs, trainingAttributeNames[category.secondary])
		if value == nil {
			return nil
		}
		secondary = *value
	}
	ddm := *determination + *discipline + *motivating
	score := 6*(*main) + 3*secondary + 2*ddm
	if category.single {
		score = 9*(*main) + 2*ddm
	}
	stars := math.Ceil(score/30) / 2
	return math.Max(0.5, math.Min(5, stars))
}

var nonRecruitableJobIDs = map[int]bool{4: true, 6: true, 8: true, 66: true, 70: true}
var nonRecruitableJobNames = map[string]bool{
	"board": true, "chairman": true, "director": true, "managing director": true,
	"owner": true, "president": true,
}

func staffRoleKeys(staff object) []any {
	families := asSlice(staff["preferredJobFamily"])
	keys := []any{}
	seen := map[string]bool{}
	for _, value := range families {
		id, ok := domainNumber(value)
		if !ok || id < 0 || id >= float64(len(staffJobFamilies)) {
			continue
		}
		label := staffJobFamilies[int(id)]
		if !seen[label] {
			keys = append(keys, label)
			seen[label] = true
		}
	}
	if len(keys) > 0 {
		return keys
	}
	role := stringValue(staff["preferredJob"])
	if role == "" {
		role = stringValue(staff["job"])
	}
	if role != "" {
		keys = append(keys, role)
	}
	return keys
}

func recruitableStaff(staff object) bool {
	job, hasJob := domainNumber(staff["preferredJobId"])
	if !hasJob {
		job, hasJob = domainNumber(staff["jobId"])
	}
	if hasJob && nonRecruitableJobIDs[int(job)] {
		return false
	}
	for _, role := range staffRoleKeys(staff) {
		if nonRecruitableJobNames[strings.ToLower(strings.TrimSpace(stringValue(role)))] {
			return false
		}
	}
	return true
}

func firstPositive(attrs object, names []string) *float64 {
	for _, name := range names {
		if value, ok := domainNumber(attrs[name]); ok && value > 0 {
			return &value
		}
	}
	return nil
}

func compileMetaPreset(data object) (*metaPreset, error) {
	baseline, ok := domainNumber(data["baseline"])
	if !ok {
		return nil, errors.New("meta preset missing baseline")
	}
	profBaseline, ok := domainNumber(data["proficiency_baseline"])
	if !ok {
		profBaseline = 20
	}
	groupScales := asObject(data["group_scale"])
	rangeByAttr := asObject(data["attr_test_ranges"])
	profTest := asObject(data["proficiency_test"])
	profPoints, _ := domainNumber(profTest["points"])
	profRange, hasProfRange := domainNumber(profTest["range"])
	if from, okFrom := domainNumber(profTest["from"]); okFrom {
		if to, okTo := domainNumber(profTest["to"]); okTo {
			profRange, hasProfRange = math.Abs(to-from), true
		}
	}
	if !hasProfRange || profRange < 1 {
		profRange = 5
	}
	result := &metaPreset{
		ignoreZero: data["ignore_zero_attributes"] == true,
		baseline: baseline, profBaseline: profBaseline,
		coefficients:     map[string]map[string][]metaSegment{},
		profCoefficients: map[string][]metaSegment{},
		synergies:        map[string][]map[string]any{},
		playerFields:     map[string]string{},
		scoreAttributes:  map[string]map[string]bool{},
	}
	for key, value := range asObject(data["player_fields"]) {
		result.playerFields[key] = stringValue(value)
	}
	for group, rawWeights := range asObject(data["position_weights"]) {
		scale, ok := domainNumber(groupScales[group])
		if !ok || scale == 0 {
			scale = 10
		}
		weights := asObject(rawWeights)
		compiled := map[string][]metaSegment{}
		for attr, rawWeight := range weights {
			if segments, ok := rawWeight.([]any); ok {
				for _, rawSegment := range segments {
					segment := asObject(rawSegment)
					from, hasFrom := domainNumber(segment["from"])
					if !hasFrom {
						from = 1
					}
					to, hasTo := domainNumber(segment["to"])
					if !hasTo {
						to = 20
					}
					points, _ := domainNumber(segment["pts"])
					coeff := 0.0
					if to > from {
						coeff = points / (scale * (to - from))
					}
					compiled[attr] = append(compiled[attr], metaSegment{from, to, coeff})
				}
			} else if weight, ok := domainNumber(rawWeight); ok {
				rangeValue, ok := domainNumber(rangeByAttr[attr])
				if !ok || rangeValue == 0 {
					rangeValue = 20 - baseline
				}
				if rangeValue != 0 {
					compiled[attr] = []metaSegment{{1, 20, weight / (scale * rangeValue)}}
				}
			}
		}
		result.coefficients[group] = compiled

		synergyList := []map[string]any{}
		if values, ok := asObject(data["synergies"])[group].([]any); ok {
			for _, value := range values {
				if synergy := asObject(value); synergy != nil {
					synergyList = append(synergyList, synergy)
				}
			}
		}
		result.synergies[group] = synergyList
		scoreAttributes := map[string]bool{}
		for attr := range compiled {
			_, isPlayerField := result.playerFields[attr]
			if attr != "Pressure" && !isPlayerField {
				scoreAttributes[attr] = true
			}
		}
		for _, synergy := range synergyList {
			for _, value := range asSlice(synergy["attributes"]) {
				attr := stringValue(value)
				_, isPlayerField := result.playerFields[attr]
				if attr != "" && attr != "Pressure" && !isPlayerField {
					scoreAttributes[attr] = true
				}
			}
		}
		result.scoreAttributes[group] = scoreAttributes

		segments := asSlice(profTest["segments"])
		if custom := asSlice(asObject(profTest["by_group"])[group]); len(custom) > 0 {
			segments = custom
		}
		if len(segments) > 0 {
			for _, rawSegment := range segments {
				segment := asObject(rawSegment)
				from, hasFrom := domainNumber(segment["from"])
				if !hasFrom {
					from = 1
				}
				to, hasTo := domainNumber(segment["to"])
				if !hasTo {
					to = 20
				}
				points, _ := domainNumber(segment["pts"])
				coeff := 0.0
				if to > from {
					coeff = points / (scale * (to - from))
				}
				result.profCoefficients[group] = append(result.profCoefficients[group], metaSegment{from, to, coeff})
			}
			sort.Slice(result.profCoefficients[group], func(i, j int) bool {
				return result.profCoefficients[group][i].from > result.profCoefficients[group][j].from
			})
		} else {
			result.profCoefficients[group] = []metaSegment{{1, 20, profPoints / (scale * profRange)}}
		}
	}
	return result, nil
}

func scoreForGroup(player object, preset *metaPreset, group, position string) (float64, bool) {
	return scoreForGroupWithAttrs(player, asObject(player["attrs"]), preset, group, position)
}

func scoreForGroupWithAttrs(player object, attrs object, preset *metaPreset, group, position string) (float64, bool) {
	return calculateGroupScore(player, attrs, preset, group, position, true)
}

func scoreForGroupBase(player object, attrs object, preset *metaPreset, group string) (float64, bool) {
	return calculateGroupScore(player, attrs, preset, group, "", false)
}

func calculateGroupScore(player object, attrs object, preset *metaPreset, group, position string, includeProficiency bool) (float64, bool) {
	weights := preset.coefficients[group]
	if len(weights) == 0 {
		return 0, false
	}
	valueFor := func(attr string) (float64, bool) {
		if attr == "Pressure" {
			value, ok := domainNumber(player["pressure"])
			return value, ok && value > 0
		}
		if source, exists := preset.playerFields[attr]; exists {
			value, ok := domainNumber(player[source])
			return value, ok && value > 0 && value <= 20
		}
		value, ok := domainNumber(attrs[attr])
		return value, ok && (!preset.ignoreZero || value != 0)
	}
	sum, hasAny := 0.0, false
	for attr, segments := range weights {
		value, ok := valueFor(attr)
		if !ok {
			continue
		}
		for _, segment := range segments {
			sum += (clamp(value, segment.from, segment.to) - clamp(preset.baseline, segment.from, segment.to)) * segment.coeff
		}
		hasAny = true
	}
	for _, synergy := range preset.synergies[group] {
		keys := asSlice(synergy["attributes"])
		if len(keys) != 2 {
			continue
		}
		first, ok1 := valueFor(stringValue(keys[0]))
		second, ok2 := valueFor(stringValue(keys[1]))
		if !ok1 || !ok2 {
			continue
		}
		from, ok := domainNumber(synergy["from"])
		if !ok {
			from = 12
		}
		to, ok := domainNumber(synergy["to"])
		if !ok {
			to = 16
		}
		points, _ := domainNumber(synergy["points"])
		if to > from && points > 0 {
			progress1 := clamp((first-from)/(to-from), 0, 1)
			progress2 := clamp((second-from)/(to-from), 0, 1)
			sum += points * math.Min(progress1, progress2)
			if progress1 > 0 && progress2 > 0 {
				hasAny = true
			}
		}
	}
	if !hasAny {
		return 0, false
	}
	proficiency := asObject(player["posProficiency"])
	if prof, ok := domainNumber(proficiency[position]); includeProficiency && ok {
		sum += proficiencyContribution(prof, preset.profBaseline, preset.profCoefficients[group])
	}
	return sum, true
}

func attributeContributionsFor(player, attrs object, preset *metaPreset, group string) object {
	weights := preset.coefficients[group]
	out := object{}
	fields := preset.playerFields
	for attr, segments := range weights {
		value, ok := domainNumber(attrs[attr])
		if attr == "Pressure" {
			value, ok = domainNumber(player["pressure"])
		} else if source, exists := fields[attr]; exists {
			value, ok = domainNumber(player[source])
			if ok && (value <= 0 || value > 20) {
				ok = false
			}
		}
		if !ok || value <= 0 {
			continue
		}
		sum := 0.0
		for _, segment := range segments {
			sum += (clamp(value, segment.from, segment.to) - clamp(preset.baseline, segment.from, segment.to)) * segment.coeff
		}
		out[attr] = sum
	}
	return out
}

func proficiencyContribution(value, baseline float64, segments []metaSegment) float64 {
	if len(segments) == 1 && segments[0].from == 1 && segments[0].to == 20 {
		multiplier := 1.0
		if value < 15 {
			multiplier = 2
		}
		return (value - baseline) * segments[0].coeff * multiplier
	}
	sum := 0.0
	for _, segment := range segments {
		sum += (clamp(value, segment.from, segment.to) - clamp(baseline, segment.from, segment.to)) * segment.coeff
	}
	if len(segments) > 0 {
		bottom := segments[len(segments)-1]
		if bottom.from > 1 {
			to := bottom.from - 1
			sum += (clamp(value, 1, to) - clamp(baseline, 1, to)) * bottom.coeff
		}
	}
	return sum
}

func playerPositions(player object) []string {
	proficiency := asObject(player["posProficiency"])
	if len(proficiency) > 0 {
		positions := []string{}
		seen := map[string]bool{}
		for _, position := range asSlice(player["posArr"]) {
			pos := stringValue(position)
			if _, exists := proficiency[pos]; exists && !seen[pos] {
				positions = append(positions, pos)
				seen[pos] = true
			}
		}
		for _, pos := range playerPositionOrder {
			if _, exists := proficiency[pos]; exists && !seen[pos] {
				positions = append(positions, pos)
				seen[pos] = true
			}
		}
		return positions
	}
	values := asSlice(player["posArr"])
	positions := make([]string, 0, len(values))
	for _, value := range values {
		positions = append(positions, stringValue(value))
	}
	return positions
}

func playerAge(player, meta object) any {
	return playerAgeWithContext(player, newDomainEnrichmentContext(meta))
}

func playerAgeWithContext(player object, context domainEnrichmentContext) any {
	year, ok := domainNumber(player["birthYear"])
	if !ok || year == 0 {
		return player["age"]
	}
	age := context.referenceYear - year
	if doy, ok := domainNumber(player["birthDoy"]); ok {
		if doy > context.referenceDoy {
			age--
		}
	}
	return age
}

func monthsUntilWithContext(expires any, context domainEnrichmentContext) any {
	expiry := stringValue(expires)
	if months, cached := context.expirationMonths[expiry]; cached {
		return months
	}
	expiration, err := time.Parse("2006-01-02", expiry)
	if err != nil {
		return nil
	}
	return expiration.Sub(context.gameNow).Hours() / 24 / 30.44
}

func isFreePlayer(player object) bool {
	rep, ok := domainNumber(player["clubRep"])
	return stringValue(player["club"]) == "" &&
		stringValue(player["nationalTeam"]) == "" && !truthy(player["nationalTeamId"]) &&
		(!ok || rep <= 0) && rep != 65535
}

func teamGroup(value any) any {
	n, ok := domainNumber(value)
	if !ok || value == "" {
		return nil
	}
	if n == 0 {
		return "first"
	}
	switch int(n) {
	case 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 30:
		return "res"
	}
	if n >= 11 {
		return "youth"
	}
	return nil
}

func playerTeamGroup(player object) any {
	if group := teamGroup(player["teamType"]); group != nil {
		return group
	}
	if player["isYouth"] == true {
		return "youth"
	}
	return nil
}

func playerClubLabel(player object) string {
	if value := stringValue(player["club"]); value != "" {
		return value
	}
	if value := stringValue(player["ownerClub"]); value != "" {
		return value
	}
	if rep, ok := domainNumber(player["clubRep"]); ok && rep > 0 && rep != 65535 {
		return "Unknown club"
	}
	return "Free agent"
}

func isOnLoan(player object) bool {
	club := foldDomain(stringValue(player["club"]))
	ownerClub := foldDomain(stringValue(player["ownerClub"]))
	return club != "" && ownerClub != "" && club != ownerClub
}

func playerStatusFlags(player object, free bool) []any {
	flags := []any{}
	if free {
		flags = append(flags, "Free")
	}
	for _, key := range []string{"listed", "loanListed", "setForRelease", "notForSale"} {
		if player[key] == true {
			switch key {
			case "listed":
				flags = append(flags, "Listed")
			case "loanListed":
				flags = append(flags, "Loan")
			case "setForRelease":
				flags = append(flags, "Release")
			case "notForSale":
				flags = append(flags, "NFS")
			}
		}
	}
	return flags
}

func isEuPlayer(player object) bool {
	if _, err := loadDomainConstants(); err != nil {
		return false
	}
	isEU := func(value any) bool {
		if id, ok := domainNumber(value); ok && euNationIDs[id] {
			return true
		}
		return euNationNames[strings.ToLower(strings.TrimSpace(stringValue(value)))]
	}
	return anyNationality(player, isEU)
}

func anyNationality(player object, matches func(any) bool) bool {
	if matches(player["natId"]) {
		return true
	}
	for _, key := range []string{"natIds", "nat"} {
		for _, value := range asSlice(player[key]) {
			if matches(value) {
				return true
			}
		}
	}
	return false
}

func projectPlayerAttrs(player object, ageValue any) object {
	return projectPlayerAttrsForPositions(player, ageValue, playerPositions(player))
}

func projectPlayerAttrsForPositions(player object, ageValue any, positions []string) object {
	return projectPlayerAttrsForScoring(player, ageValue, positions, nil)
}

func projectPlayerAttrsForScoring(player object, ageValue any, positions []string, preset *metaPreset) object {
	ca, hasCA := domainNumber(player["ca"])
	pa, hasPA := domainNumber(player["pa"])
	attrs := asObject(player["attrs"])
	if !hasCA || !hasPA || pa <= ca || len(attrs) == 0 {
		return nil
	}
	constants, err := loadDomainConstants()
	if err != nil {
		return nil
	}
	groups := []string{}
	seen := map[string]bool{}
	for _, position := range positions {
		group := projectionGroupByPosition[position]
		if group != "" && constants.Projection[group] != nil && !seen[group] {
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
		if preset != nil && !isScoredPlayerAttribute(attr, positions, preset) {
			continue
		}
		value, ok := domainNumber(rawValue)
		if !ok || hiddenProjectionAttrs[attr] {
			continue
		}
		delta, count := 0.0, 0
		for _, group := range groups {
			profile := constants.Projection[group][attr]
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

func isScoredPlayerAttribute(attr string, positions []string, preset *metaPreset) bool {
	for _, position := range positions {
		if preset.scoreAttributes[preset.positionGroup(position)][attr] {
			return true
		}
	}
	return false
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

func scorePlayerRoles(player object) (map[string]float64, []any) {
	constants, err := loadDomainConstants()
	if err != nil {
		return map[string]float64{}, []any{}
	}
	attrs := asObject(player["attrs"])
	if attrs == nil {
		return map[string]float64{}, []any{}
	}
	positions := playerPositions(player)
	isGK := false
	for _, position := range positions {
		if position == "GK" {
			isGK = true
			break
		}
	}
	scores := map[string]float64{}
	type roleResult struct {
		id    string
		score float64
	}
	results := []roleResult{}
	for _, role := range constants.Roles {
		if len(positions) > 0 {
			matches, roleGK := false, false
			for _, position := range role.Pos {
				roleGK = roleGK || position == "GK"
				for _, playerPosition := range positions {
					matches = matches || position == playerPosition
				}
			}
			if !matches || roleGK != isGK {
				continue
			}
		}
		sum, weight := 0.0, 0.0
		for _, attr := range role.Key {
			if value, ok := domainNumber(attrs[attr]); ok {
				sum += value * 2
				weight += 2
			}
		}
		for _, attr := range role.Pref {
			if value, ok := domainNumber(attrs[attr]); ok {
				sum += value
				weight++
			}
		}
		if weight == 0 {
			continue
		}
		score := sum / weight
		scores[role.ID] = score
		results = append(results, roleResult{role.ID, score})
	}
	sort.SliceStable(results, func(i, j int) bool { return results[i].score > results[j].score })
	best := make([]any, 0, min(5, len(results)))
	for i := 0; i < len(results) && i < 5; i++ {
		best = append(best, object{
			"id": results[i].id, "score": results[i].score,
			"name": constants.RoleLabels[results[i].id],
		})
	}
	return scores, best
}

func playerNationLabel(player object) string {
	constants, err := loadDomainConstants()
	if err != nil {
		return "–"
	}
	values, ok := player["nat"].([]any)
	if !ok || len(values) == 0 {
		return "–"
	}
	names := make([]string, 0, len(values))
	for _, value := range values {
		if id, ok := domainNumber(value); ok {
			details := constants.Nations[strconv.FormatInt(int64(id), 10)]
			if len(details) > 0 {
				names = append(names, stringValue(details[0]))
				continue
			}
		}
		if name := stringValue(value); name != "" {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "–"
	}
	return strings.Join(names, ", ")
}

func asObject(value any) object {
	switch result := value.(type) {
	case map[string]any:
		return result
	case map[string]float64:
		converted := object{}
		for key, value := range result {
			converted[key] = value
		}
		return converted
	case map[string]string:
		converted := object{}
		for key, value := range result {
			converted[key] = value
		}
		return converted
	}
	return nil
}

func asRows(value any) []object {
	values := asSlice(value)
	rows := make([]object, 0, len(values))
	for _, value := range values {
		if row := asObject(value); row != nil {
			rows = append(rows, row)
		}
	}
	return rows
}

func asSlice(value any) []any {
	values, _ := value.([]any)
	return values
}

func domainNumber(value any) (float64, bool) {
	switch value := value.(type) {
	case float64:
		return value, !math.IsNaN(value) && !math.IsInf(value, 0)
	case float32:
		return float64(value), true
	case int:
		return float64(value), true
	case int64:
		return float64(value), true
	case json.Number:
		n, err := value.Float64()
		return n, err == nil
	case string:
		if strings.TrimSpace(value) == "" {
			return 0, false
		}
		n, err := strconv.ParseFloat(value, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

func asFloat(value any) float64 {
	n, _ := domainNumber(value)
	return n
}

func stringValue(value any) string {
	if value == nil {
		return ""
	}
	if value, ok := value.(string); ok {
		return value
	}
	return ""
}

func truthy(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case bool:
		return value
	case string:
		return value != ""
	case float64:
		return value != 0
	case float32:
		return value != 0
	case int:
		return value != 0
	case int64:
		return value != 0
	default:
		return true
	}
}

func clamp(value, minimum, maximum float64) float64 {
	return math.Max(minimum, math.Min(maximum, value))
}
