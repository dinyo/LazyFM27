package main

import (
	"errors"
	"math"
	"sort"
)

// CalculateSquadAnalysis returns exact-position membership and aggregate
// metrics; the frontend only resolves IDs and formats the resulting values.
func (a *App) CalculateSquadAnalysis(request object) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	players := selectDomainPlayers(asRows(a.domainSnapshot["players"]), asSlice(request["ids"]))
	if request["hideLoan"] == true {
		eligible := make([]object, 0, len(players))
		for _, player := range players {
			if !isOnLoan(player) {
				eligible = append(eligible, player)
			}
		}
		players = eligible
	}
	meta := domainMetaForGender(asObject(a.domainSnapshot["meta"]), request["gender"])
	if club, hasClub := request["club"]; hasClub {
		clubName := stringValue(club)
		filteredPlayers := make([]object, 0, len(players))
		for _, player := range players {
			if domainPlayerMatchesClub(player, clubName, meta) && domainGenderMatches(player, request["gender"]) {
				filteredPlayers = append(filteredPlayers, player)
			}
		}
		players = filteredPlayers
	} else if request["gender"] != nil {
		filteredPlayers := make([]object, 0, len(players))
		for _, player := range players {
			if domainGenderMatches(player, request["gender"]) {
				filteredPlayers = append(filteredPlayers, player)
			}
		}
		players = filteredPlayers
	}
	groups := stringSet(asSlice(request["groups"]))
	positionOrder := []string{}
	if rawFormation, hasFormation := request["formation"]; hasFormation {
		var err error
		positionOrder, err = domainFormationPositions(asSlice(rawFormation))
		if err != nil {
			return nil, err
		}
	} else {
		seen := map[string]bool{}
		for _, rawPosition := range asSlice(request["positions"]) {
			position := stringValue(rawPosition)
			if position != "" && !seen[position] {
				positionOrder = append(positionOrder, position)
				seen[position] = true
			}
		}
	}
	positions := make(map[string]bool, len(positionOrder))
	for _, position := range positionOrder {
		positions[position] = true
	}
	threshold := clamp(valueOr(request["threshold"], 15), 1, 20)
	sortOptions := asObject(request["sort"])
	sortKey := stringValue(sortOptions["key"])
	sortDirection := asFloat(sortOptions["dir"])
	if sortDirection == 0 {
		sortDirection = -1
	}

	filtered := make([]object, 0, len(players))
	byPosition := map[string][]object{}
	for _, position := range positionOrder {
		if positions[position] {
			byPosition[position] = []object{}
		}
	}
	for _, player := range players {
		group := squadTeamGroup(player, meta)
		if !groups[group] {
			continue
		}
		filtered = append(filtered, player)
		for position := range byPosition {
			if hasDomainPosition(player, position, threshold) {
				byPosition[position] = append(byPosition[position], player)
			}
		}
	}
	for position, rows := range byPosition {
		sort.SliceStable(rows, func(i, j int) bool {
			left := comparisonSortValue(rows[i], sortKey, position, object{})
			right := comparisonSortValue(rows[j], sortKey, position, object{})
			if isEmptyValue(left) {
				return false
			}
			if isEmptyValue(right) {
				return true
			}
			comparison := compareDomainValues(left, right)
			return float64(comparison)*sortDirection < 0
		})
		byPosition[position] = rows
	}

	caValues := []any{}
	ageValues := []any{}
	for _, player := range filtered {
		if value, ok := domainNumber(player["ca"]); ok && value > 0 {
			caValues = append(caValues, value)
		}
		if age, ok := domainNumber(asObject(player["_domain"])["age"]); ok && age > 0 {
			ageValues = append(ageValues, age)
		}
	}
	positionResults := object{}
	for position, rows := range byPosition {
		metrics := object{}
		for _, metric := range []string{"ca", "pa", "meta", "metapa", "age"} {
			values := []any{}
			for _, player := range rows {
				value, ok := analysisMetric(player, metric, position)
				if ok {
					values = append(values, value)
				}
			}
			metrics[metric] = domainMetricStats(values)
		}
		ids := make([]any, 0, len(rows))
		for _, player := range rows {
			ids = append(ids, player["id"])
		}
		positionResults[position] = object{"ids": ids, "stats": metrics}
	}
	filteredIDs := make([]any, 0, len(filtered))
	for _, player := range filtered {
		filteredIDs = append(filteredIDs, player["id"])
	}
	lineups := object{}
	if rawFormation, ok := request["formation"]; ok {
		formation, err := parseDomainFormation(asSlice(rawFormation))
		if err != nil {
			return nil, err
		}
		eligible := make([]object, 0, len(filtered))
		for _, player := range filtered {
			if !isOnLoan(player) {
				eligible = append(eligible, player)
			}
		}
		scores := indexDomainScores(eligible, "meta")
		primary, err := calculateDomainLineup(eligible, formation, scores, threshold)
		if err != nil {
			return nil, err
		}
		assigned := assignedDomainPlayers(primary)
		remaining := make([]object, 0, len(eligible))
		for _, player := range eligible {
			if !assigned[idKey(player["id"])] {
				remaining = append(remaining, player)
			}
		}
		backup, err := calculateDomainLineup(remaining, formation, scores, threshold)
		if err != nil {
			return nil, err
		}
		lineups["primary"] = primary
		lineups["backup"] = backup
	}
	return object{
		"lineups": lineups,
		"summary": object{
			"size": len(filtered),
			"ca":   domainMetricStats(caValues),
			"age":  domainMetricStats(ageValues),
		},
		"filteredIds":   filteredIDs,
		"positionOrder": positionOrder,
		"positions":     positionResults,
	}, nil
}

func domainFormationPositions(raw []any) ([]string, error) {
	formation, err := parseDomainFormation(raw)
	if err != nil {
		return nil, err
	}
	selected := map[string]bool{}
	for _, slot := range formation {
		for _, position := range slotFMPositions(slot) {
			selected[position] = true
		}
	}
	positions := make([]string, 0, len(selected))
	for _, position := range bestXIPositions {
		if selected[position] {
			positions = append(positions, position)
		}
	}
	return positions, nil
}

func hasDomainPosition(player object, position string, threshold float64) bool {
	proficiency := asObject(player["posProficiency"])
	if len(proficiency) > 0 {
		value, ok := domainNumber(proficiency[position])
		return ok && value >= threshold
	}
	for _, raw := range asSlice(player["posArr"]) {
		if stringValue(raw) == position {
			return true
		}
	}
	return false
}

func analysisMetric(player object, metric, position string) (float64, bool) {
	switch metric {
	case "ca", "pa":
		value, ok := domainNumber(player[metric])
		return value, ok && value > 0
	case "meta":
		return queryScore(asObject(player["_domain"]), "meta", position)
	case "metapa":
		return queryScore(asObject(player["_domain"]), "metaPa", position)
	case "age":
		value, ok := domainNumber(asObject(player["_domain"])["age"])
		return value, ok && value > 0
	default:
		return 0, false
	}
}

func domainMetricStats(values []any) any {
	var count int
	var total float64
	minimum, maximum := math.Inf(1), math.Inf(-1)
	for _, raw := range values {
		value, ok := domainNumber(raw)
		if !ok || math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		count++
		total += value
		minimum = math.Min(minimum, value)
		maximum = math.Max(maximum, value)
	}
	if count == 0 {
		return nil
	}
	return object{"min": minimum, "average": total / float64(count), "max": maximum}
}
