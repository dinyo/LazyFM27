package main

import (
	"errors"
	"math"
	"sort"
	"strings"
)

var bestXIPositions = []string{
	"GK", "DC", "DL", "DR", "WBL", "WBR", "DM", "MC",
	"ML", "MR", "AML", "AMR", "AMC", "ST",
}

type domainSlot struct {
	Role string  `json:"role"`
	Line string  `json:"line"`
	Side string  `json:"side"`
	T    float64 `json:"t"`
	L    float64 `json:"l"`
}

type domainCandidate struct {
	player object
	score  float64
	group  string
	pos    string
}

type domainLineupResult struct {
	Lineup  []any   `json:"lineup"`
	Score   float64 `json:"score"`
	Average any     `json:"average"`
	Filled  int     `json:"filled"`
}

// CalculateBestXI performs lineup assignment, position scoring indexes and
// remaining-player grouping entirely in Go. Request IDs preserve UI team order.
func (a *App) CalculateBestXI(request object) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	constants, err := loadDomainConstants()
	if err != nil {
		return nil, err
	}
	players := selectDomainPlayers(asRows(a.domainSnapshot["players"]), asSlice(request["ids"]))
	meta := asObject(a.domainSnapshot["meta"])
	clubMeta := domainMetaForGender(meta, request["gender"])
	if _, hasGender := request["gender"]; hasGender {
		filtered := make([]object, 0, len(players))
		for _, player := range players {
			if domainGenderMatches(player, request["gender"]) {
				filtered = append(filtered, player)
			}
		}
		players = filtered
	}
	if club, hasClub := request["club"]; hasClub {
		clubName := stringValue(club)
		filtered := make([]object, 0, len(players))
		for _, player := range players {
			if domainPlayerMatchesClub(player, clubName, clubMeta) {
				filtered = append(filtered, player)
			}
		}
		players = filtered
	}
	if rawGroups, hasGroups := request["groups"]; hasGroups {
		groups := stringSet(asSlice(rawGroups))
		filtered := make([]object, 0, len(players))
		for _, player := range players {
			if groups[squadTeamGroup(player, clubMeta)] {
				filtered = append(filtered, player)
			}
		}
		players = filtered
	}
	squadIDs := make([]any, 0, len(players))
	activeSquadIDs := make([]any, 0, len(players))
	ignoredSet := map[string]bool{}
	for _, id := range asSlice(request["ignoredIds"]) {
		ignoredSet[idKey(id)] = true
	}
	ignoredIDs := []any{}
	squad := make([]object, 0, len(players))
	for _, player := range players {
		id := player["id"]
		squadIDs = append(squadIDs, id)
		if ignoredSet[idKey(id)] || isOnLoan(player) {
			ignoredIDs = append(ignoredIDs, id)
			continue
		}
		activeSquadIDs = append(activeSquadIDs, id)
		squad = append(squad, player)
	}
	threshold := clamp(valueOr(request["threshold"], 15), 1, 20)
	metaScores := indexDomainScores(squad, "meta")
	paScores := indexDomainScores(squad, "metapa")

	if request["auto"] == true {
		bestKey := ""
		var best *domainLineupResult
		bestAverage := math.Inf(-1)
		bestFilled := -1
		for _, key := range constants.FormationOrder {
			formation := constants.Formations[key]
			candidate, err := calculateDomainLineup(squad, formation, metaScores, threshold)
			if err != nil {
				continue
			}
			average := math.Inf(-1)
			if value, ok := domainNumber(candidate.Average); ok {
				average = value
			}
			if candidate.Filled > bestFilled || candidate.Filled == bestFilled && average > bestAverage {
				bestKey, best = key, candidate
				bestFilled, bestAverage = candidate.Filled, average
			}
		}
		return object{
			"key": bestKey, "result": best,
			"scores":   exportDomainScores(squad, metaScores),
			"squadIds": squadIDs, "activeSquadIds": activeSquadIDs, "ignoredIds": ignoredIDs,
		}, nil
	}

	formation, err := parseDomainFormation(asSlice(request["formation"]))
	if err != nil {
		return nil, err
	}
	metaResult, err := calculateDomainLineup(squad, formation, metaScores, threshold)
	if err != nil {
		return nil, err
	}
	paResult, err := calculateDomainLineup(squad, formation, paScores, threshold)
	if err != nil {
		return nil, err
	}
	return object{
		"meta":   metaResult,
		"metapa": paResult,
		"scores": object{
			"meta":   exportDomainScores(squad, metaScores),
			"metapa": exportDomainScores(squad, paScores),
		},
		"remaining": object{
			"meta":   remainingDomainPlayers(squad, metaScores, threshold, assignedDomainPlayers(metaResult)),
			"metapa": remainingDomainPlayers(squad, paScores, threshold, assignedDomainPlayers(paResult)),
		},
		"squadIds": squadIDs, "activeSquadIds": activeSquadIDs, "ignoredIds": ignoredIDs,
	}, nil
}

func assignedDomainPlayers(result *domainLineupResult) map[string]bool {
	assigned := map[string]bool{}
	for _, rawSlot := range result.Lineup {
		if playerID := asObject(rawSlot)["playerId"]; playerID != nil {
			assigned[idKey(playerID)] = true
		}
	}
	return assigned
}

func selectDomainPlayers(players []object, ids []any) []object {
	if ids == nil {
		return players
	}
	byID := make(map[string]object, len(players))
	for _, player := range players {
		byID[idKey(player["id"])] = player
	}
	selected := make([]object, 0, len(ids))
	seen := map[string]bool{}
	for _, rawID := range ids {
		id := idKey(rawID)
		if player := byID[id]; player != nil && !seen[id] {
			selected = append(selected, player)
			seen[id] = true
		}
	}
	return selected
}

func indexDomainScores(players []object, mode string) map[string]map[string]float64 {
	index := make(map[string]map[string]float64, len(players))
	field := "metaByPosition"
	if mode == "metapa" {
		field = "metaPaByPosition"
	}
	for _, player := range players {
		domain := asObject(player["_domain"])
		values := asObject(domain[field])
		byPosition := map[string]float64{}
		for position, rawScore := range values {
			if score, ok := domainNumber(rawScore); ok && player["attrs"] != nil {
				byPosition[position] = score
			}
		}
		index[idKey(player["id"])] = byPosition
	}
	return index
}

func exportDomainScores(players []object, scores map[string]map[string]float64) object {
	result := object{}
	for _, player := range players {
		id := idKey(player["id"])
		positions := object{}
		for pos, score := range scores[id] {
			positions[pos] = score
		}
		result[id] = positions
	}
	return result
}

func parseDomainFormation(values []any) ([]domainSlot, error) {
	if len(values) != 11 {
		return nil, errors.New("formation must contain exactly eleven slots")
	}
	slots := make([]domainSlot, 0, len(values))
	for _, raw := range values {
		data := asObject(raw)
		slot := domainSlot{
			Role: stringValue(data["role"]), Line: stringValue(data["line"]),
			Side: stringValue(data["side"]), T: asFloat(data["t"]), L: asFloat(data["l"]),
		}
		if slot.Role == "" || slot.Line == "" || slot.Side == "" ||
			slot.T < 0 || slot.T > 100 || slot.L < 0 || slot.L > 100 {
			return nil, errors.New("formation contains an invalid slot")
		}
		slots = append(slots, slot)
	}
	return slots, nil
}

func calculateDomainLineup(
	squad []object,
	formation []domainSlot,
	scores map[string]map[string]float64,
	threshold float64,
) (*domainLineupResult, error) {
	if len(formation) != 11 {
		return nil, errors.New("formation must contain exactly eleven slots")
	}
	candidates := make([][]domainCandidate, len(formation))
	for slotIndex, slot := range formation {
		allowed := slotFMPositions(slot)
		for _, player := range squad {
			candidate, ok := bestDomainCandidate(player, slot, allowed, scores, threshold)
			if ok {
				candidates[slotIndex] = append(candidates[slotIndex], candidate)
			}
		}
		sort.SliceStable(candidates[slotIndex], func(i, j int) bool {
			return candidates[slotIndex][i].score > candidates[slotIndex][j].score
		})
		if len(candidates[slotIndex]) > 11 {
			candidates[slotIndex] = candidates[slotIndex][:11]
		}
	}

	pool := []object{}
	seen := map[string]bool{}
	allScores := []float64{}
	for _, list := range candidates {
		for _, candidate := range list {
			allScores = append(allScores, candidate.score)
			id := idKey(candidate.player["id"])
			if !seen[id] {
				seen[id] = true
				pool = append(pool, candidate.player)
			}
		}
	}
	minScore, maxAbs := 0.0, 0.0
	if len(allScores) > 0 {
		minScore = allScores[0]
		maxScore := allScores[0]
		for _, score := range allScores[1:] {
			minScore = math.Min(minScore, score)
			maxScore = math.Max(maxScore, score)
		}
		maxAbs = math.Max(math.Abs(minScore), math.Abs(maxScore))
	}
	bonus := (2*maxAbs + 1) * float64(len(formation)+1)
	forbidden := bonus + math.Abs(minScore) + 1
	candidateMaps := make([]map[string]domainCandidate, len(formation))
	costs := make([][]float64, len(formation))
	for slotIndex, list := range candidates {
		candidateMaps[slotIndex] = map[string]domainCandidate{}
		row := make([]float64, 0, len(pool)+len(formation))
		for _, candidate := range list {
			candidateMaps[slotIndex][idKey(candidate.player["id"])] = candidate
		}
		for _, player := range pool {
			if candidate, ok := candidateMaps[slotIndex][idKey(player["id"])]; ok {
				row = append(row, -(bonus + candidate.score))
			} else {
				row = append(row, forbidden)
			}
		}
		for range formation {
			row = append(row, 0)
		}
		costs[slotIndex] = row
	}
	assignment := solveDomainAssignment(costs)
	lineup := make([]any, len(formation))
	score, filled := 0.0, 0
	for index, slot := range formation {
		column := assignment[index]
		if column >= 0 && column < len(pool) {
			player := pool[column]
			if candidate, ok := candidateMaps[index][idKey(player["id"])]; ok {
				lineup[index] = object{
					"playerId": player["id"], "score": candidate.score,
					"group": candidate.group, "pos": candidate.pos,
					"role": slot.Role, "t": slot.T, "l": slot.L,
				}
				score += candidate.score
				filled++
				continue
			}
		}
		allowed := slotFMPositions(slot)
		pos := ""
		if len(allowed) > 0 {
			pos = allowed[0]
		}
		lineup[index] = object{
			"playerId": nil, "score": 0, "group": slotMetaGroup(slot),
			"pos": pos, "role": slot.Role, "t": slot.T, "l": slot.L,
		}
	}
	var average any
	if filled > 0 {
		average = score / float64(filled)
	}
	return &domainLineupResult{Lineup: lineup, Score: score, Average: average, Filled: filled}, nil
}

func playerMetaGroup(player object, pos string) string {
	groups := asObject(asObject(player["_domain"])["metaGroupByPosition"])
	if group := stringValue(groups[pos]); group != "" {
		return group
	}
	return metaGroupByPosition[pos]
}

func bestDomainCandidate(
	player object,
	slot domainSlot,
	allowed []string,
	scores map[string]map[string]float64,
	threshold float64,
) (domainCandidate, bool) {
	if player["attrs"] == nil || !canPlayDomainSlot(player, slot) {
		return domainCandidate{}, false
	}
	proficiency := asObject(player["posProficiency"])
	hasProficiency := len(proficiency) > 0
	playerPositions := playerPositions(player)
	var best domainCandidate
	found := false
	for _, pos := range allowed {
		if hasProficiency {
			prof, ok := domainNumber(proficiency[pos])
			if !ok || prof < threshold {
				continue
			}
		} else if !stringSliceHas(playerPositions, pos) {
			continue
		}
		score, ok := scores[idKey(player["id"])][pos]
		if !ok || math.IsNaN(score) || math.IsInf(score, 0) {
			continue
		}
		if !found || score > best.score {
			best = domainCandidate{player: player, score: score, group: playerMetaGroup(player, pos), pos: pos}
			found = true
		}
	}
	return best, found
}

func canPlayDomainSlot(player object, slot domainSlot) bool {
	positions := playerPositions(player)
	if len(positions) == 0 {
		return false
	}
	has := func(values ...string) bool { return stringSliceAny(positions, values) }
	switch slot.Role {
	case "gk", "sk":
		return has("GK")
	case "cd", "bpd":
		return has("DC")
	case "fb", "wb":
		switch slot.Side {
		case "L", "CL":
			return has("DL", "WBL")
		case "R", "CR":
			return has("DR", "WBR")
		default:
			return has("DL", "DR", "WBL", "WBR")
		}
	case "dm", "dlp", "bwm":
		return has("DM")
	case "cm", "b2b", "ap":
		return has("MC")
	case "wing", "if":
		if slot.Side == "L" || slot.Side == "CL" {
			return has("AML", "ML")
		}
		if slot.Side == "R" || slot.Side == "CR" {
			return has("AMR", "MR")
		}
		return has("AML", "AMR", "ML", "MR")
	case "am":
		return has("AMC")
	case "af", "poacher", "tm", "cf":
		return has("ST")
	default:
		return false
	}
}

func slotFMPositions(slot domainSlot) []string {
	switch slot.Role {
	case "gk", "sk":
		return []string{"GK"}
	case "cd", "bpd":
		return []string{"DC"}
	case "fb":
		if slot.Side == "L" || slot.Side == "CL" {
			return []string{"DL"}
		}
		if slot.Side == "R" || slot.Side == "CR" {
			return []string{"DR"}
		}
		return []string{"DL", "DR"}
	case "wb":
		if slot.Side == "L" || slot.Side == "CL" {
			return []string{"WBL"}
		}
		if slot.Side == "R" || slot.Side == "CR" {
			return []string{"WBR"}
		}
		return []string{"WBL", "WBR"}
	case "dm", "dlp", "bwm":
		return []string{"DM"}
	case "cm", "b2b", "ap":
		return []string{"MC"}
	case "wing", "if":
		if slot.Line == "am" {
			if slot.Side == "L" || slot.Side == "CL" {
				return []string{"AML"}
			}
			if slot.Side == "R" || slot.Side == "CR" {
				return []string{"AMR"}
			}
			return []string{"AML", "AMR"}
		}
		if slot.Side == "L" || slot.Side == "CL" {
			return []string{"ML"}
		}
		if slot.Side == "R" || slot.Side == "CR" {
			return []string{"MR"}
		}
		return []string{"ML", "MR"}
	case "am":
		return []string{"AMC"}
	case "af", "poacher", "tm", "cf":
		return []string{"ST"}
	default:
		return []string{}
	}
}

func slotMetaGroup(slot domainSlot) any {
	switch slot.Role {
	case "gk", "sk":
		return "GK"
	case "cd", "bpd":
		return "DC"
	case "fb", "wb":
		return "FB"
	case "dm", "dlp", "bwm":
		return "DM"
	case "cm", "b2b", "ap":
		return "MC"
	case "wing", "if":
		if slot.Line == "cm" {
			return "WM"
		}
		return "AM"
	case "am":
		return "AM"
	case "af", "poacher", "tm", "cf":
		return "ST"
	default:
		return nil
	}
}

func solveDomainAssignment(costs [][]float64) []int {
	rows := len(costs)
	if rows == 0 {
		return []int{}
	}
	columns := len(costs[0])
	rowPotential := make([]float64, rows+1)
	colPotential := make([]float64, columns+1)
	matchedRow := make([]int, columns+1)
	previousColumn := make([]int, columns+1)
	for row := 1; row <= rows; row++ {
		matchedRow[0] = row
		currentColumn := 0
		minCost := make([]float64, columns+1)
		used := make([]bool, columns+1)
		for col := 1; col <= columns; col++ {
			minCost[col] = math.Inf(1)
		}
		for {
			used[currentColumn] = true
			currentRow := matchedRow[currentColumn]
			delta := math.Inf(1)
			nextColumn := 0
			for col := 1; col <= columns; col++ {
				if used[col] {
					continue
				}
				reduced := costs[currentRow-1][col-1] - rowPotential[currentRow] - colPotential[col]
				if reduced < minCost[col] {
					minCost[col] = reduced
					previousColumn[col] = currentColumn
				}
				if minCost[col] < delta {
					delta, nextColumn = minCost[col], col
				}
			}
			for col := 0; col <= columns; col++ {
				if used[col] {
					rowPotential[matchedRow[col]] += delta
					colPotential[col] -= delta
				} else if col > 0 {
					minCost[col] -= delta
				}
			}
			currentColumn = nextColumn
			if matchedRow[currentColumn] == 0 {
				break
			}
		}
		for {
			next := previousColumn[currentColumn]
			matchedRow[currentColumn] = matchedRow[next]
			currentColumn = next
			if currentColumn == 0 {
				break
			}
		}
	}
	assignment := make([]int, rows)
	for i := range assignment {
		assignment[i] = -1
	}
	for col := 1; col <= columns; col++ {
		if matchedRow[col] > 0 {
			assignment[matchedRow[col]-1] = col - 1
		}
	}
	return assignment
}

func remainingDomainPlayers(
	players []object,
	scores map[string]map[string]float64,
	threshold float64,
	assigned map[string]bool,
) []any {
	groups := map[string][]any{}
	for _, pos := range bestXIPositions {
		groups[pos] = []any{}
	}
	for _, player := range players {
		if assigned[idKey(player["id"])] {
			continue
		}
		proficiency := asObject(player["posProficiency"])
		hasProficiency := len(proficiency) > 0
		for _, pos := range bestXIPositions {
			var prof any
			if hasProficiency {
				value, ok := domainNumber(proficiency[pos])
				if !ok || value < threshold {
					continue
				}
				prof = value
			} else if !stringSliceHas(playerPositions(player), pos) {
				continue
			}
			var score any
			if value, ok := scores[idKey(player["id"])][pos]; ok {
				score = value
			}
			groups[pos] = append(groups[pos], object{
				"playerId": player["id"], "pos": pos, "group": playerMetaGroup(player, pos),
				"proficiency": prof, "score": score,
			})
		}
	}
	result := []any{}
	for _, pos := range bestXIPositions {
		rows := groups[pos]
		if len(rows) == 0 {
			continue
		}
		sort.SliceStable(rows, func(i, j int) bool {
			left, leftOK := domainNumber(asObject(rows[i])["score"])
			right, rightOK := domainNumber(asObject(rows[j])["score"])
			if leftOK != rightOK {
				return leftOK
			}
			if leftOK && left != right {
				return left > right
			}
			leftPlayer := playerByDomainID(players, asObject(rows[i])["playerId"])
			rightPlayer := playerByDomainID(players, asObject(rows[j])["playerId"])
			return strings.ToLower(stringValue(leftPlayer["name"])) < strings.ToLower(stringValue(rightPlayer["name"]))
		})
		result = append(result, object{"pos": pos, "rows": rows})
	}
	return result
}

func playerByDomainID(players []object, rawID any) object {
	id := idKey(rawID)
	for _, player := range players {
		if idKey(player["id"]) == id {
			return player
		}
	}
	return nil
}

func stringSliceHas(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func stringSliceAny(values []string, targets []string) bool {
	for _, target := range targets {
		if stringSliceHas(values, target) {
			return true
		}
	}
	return false
}
