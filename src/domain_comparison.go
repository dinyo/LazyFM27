package main

import (
	"errors"
	"sort"
	"strings"
)

// CalculateComparisonRows filters candidates by team group and exact position,
// sorts them by the selected metric, and applies each table's result limit.
func (a *App) CalculateComparisonRows(request object) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	groups := stringSet(asSlice(request["groups"]))
	positions := asSlice(request["positions"])
	threshold := clamp(valueOr(request["threshold"], 15), 1, 20)
	sources := asObject(request["sources"])
	sortOptions := asObject(request["sort"])
	limits := asObject(request["limits"])
	meta := domainMetaForGender(asObject(a.domainSnapshot["meta"]), request["gender"])
	result := object{"club": object{}, "shortlist": object{}}
	allPlayers := asRows(a.domainSnapshot["players"])
	for _, sourceName := range []string{"club", "shortlist"} {
		sourceConfig := asObject(sources[sourceName])
		players := selectDomainPlayers(allPlayers, asSlice(sourceConfig["ids"]))
		if club, hasClub := sourceConfig["club"]; hasClub {
			clubName := stringValue(club)
			filteredPlayers := make([]object, 0, len(players))
			for _, player := range players {
				matchesClub := domainPlayerMatchesClub(player, clubName, meta) &&
					domainGenderMatches(player, request["gender"])
				if sourceName == "club" && matchesClub || sourceName == "shortlist" && !matchesClub {
					filteredPlayers = append(filteredPlayers, player)
				}
			}
			players = filteredPlayers
		}
		candidates := make([]object, 0, len(players))
		for _, player := range players {
			if request["hideLoan"] == true && isOnLoan(player) {
				continue
			}
			if domainGenderMatches(player, request["gender"]) &&
				(sourceName == "shortlist" || groups[squadTeamGroup(player, meta)]) {
				candidates = append(candidates, player)
			}
		}
		sortConfig := asObject(sortOptions[sourceName])
		sortKey := stringValue(sortConfig["key"])
		direction := asFloat(sortConfig["dir"])
		if direction == 0 {
			direction = -1
		}
		requestForSort := object{
			"filters": object{}, "metaViewPos": "",
		}
		rowsByPosition := object{}
		for _, rawPosition := range positions {
			position := stringValue(rawPosition)
			rows := make([]indexedDomainPlayer, 0, len(candidates))
			for index, player := range candidates {
				if !hasDomainPosition(player, position, threshold) {
					continue
				}
				rows = append(rows, indexedDomainPlayer{
					player: player,
					index:  index,
					value:  comparisonSortValue(player, sortKey, position, requestForSort),
				})
			}
			sort.SliceStable(rows, func(i, j int) bool {
				left, right := rows[i].value, rows[j].value
				if isEmptyValue(left) {
					return false
				}
				if isEmptyValue(right) {
					return true
				}
				comparison := compareNaturalDomainValues(left, right)
				if comparison == 0 {
					return rows[i].index < rows[j].index
				}
				return float64(comparison)*direction < 0
			})
			limit := int(valueOr(asObject(limits[sourceName])[position], 5))
			if limit < 0 {
				limit = 0
			}
			if limit < len(rows) {
				rows = rows[:limit]
			}
			ids := make([]any, 0, len(rows))
			for _, row := range rows {
				ids = append(ids, row.player["id"])
			}
			rowsByPosition[position] = ids
		}
		result[sourceName] = rowsByPosition
	}
	return result, nil
}

func comparisonSortValue(player object, key, position string, request object) any {
	domain := asObject(player["_domain"])
	switch key {
	case "name":
		return valueOrText(player["name"], "")
	case "age":
		value := firstDomain(domain["age"], player["age"])
		if age, ok := domainNumber(value); ok && age > 0 {
			return age
		}
		return nil
	case "pos":
		if text := stringValue(player["pos"]); text != "" {
			return text
		}
		positions := stringValues(asSlice(player["posArr"]))
		if len(positions) > 0 {
			return strings.Join(positions, ", ")
		}
		return "–"
	case "club":
		return valueOrText(domain["clubLabel"], "Free agent")
	case "div":
		return valueOrText(player["div"], "")
	case "nat":
		return valueOrText(domain["nationLabel"], "–")
	case "eu":
		if domain["eu"] == true {
			return 1.0
		}
		return 0.0
	case "ca", "pa":
		if value, ok := domainNumber(player[key]); ok && value > 0 {
			return value
		}
		return nil
	case "meta", "metapa":
		domainKey := key
		if key == "metapa" {
			domainKey = "metaPa"
		}
		value, ok := queryScore(domain, domainKey, position)
		if ok {
			return value
		}
		return nil
	case "growth":
		if value, ok := domainNumber(domain["growth"]); ok {
			return value
		}
		return nil
	case "valueBefore":
		return firstDomain(domain["valueBefore"], player["value"])
	case "value", "fee", "wage", "height", "clubRep", "worldRep",
		"playingTimeHappiness", "expires", "gameInterest":
		return player[key]
	case "interest":
		return player["gameInterest"]
	case "status":
		return strings.Join(stringValues(asSlice(domain["statusFlags"])), ", ")
	case "foot":
		return comparisonFootLabel(player["foot"])
	default:
		return playerSortValue(player, key, request, nil)
	}
}

func comparisonFootLabel(raw any) string {
	value := strings.TrimSpace(stringValue(raw))
	switch strings.ToLower(value) {
	case "right", "rechts":
		return "Right"
	case "left", "links":
		return "Left"
	case "both", "beide":
		return "Both"
	case "":
		return "–"
	default:
		return value
	}
}
