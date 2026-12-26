package main

import (
	"errors"
	"sort"
	"strconv"
	"strings"
)

// PlayersById returns the full row objects for a small set of IDs. Remote
// views use this to render the handful of players returned by Go analytics
// without ever downloading the whole snapshot to the renderer.
func (a *App) PlayersById(ids []any) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	wanted := make(map[string]bool, len(ids))
	for _, id := range ids {
		wanted[idKey(id)] = true
	}
	out := object{}
	for _, player := range asRows(a.domainSnapshot["players"]) {
		id := idKey(player["id"])
		if wanted[id] {
			out[id] = player
		}
	}
	for _, staff := range asRows(a.domainSnapshot["staff"]) {
		id := idKey(staff["id"])
		if wanted[id] {
			out[id] = staff
		}
	}
	return out, nil
}

// WindowClubPlayers returns the manager's club squad for the My Player row
// highlighting. It is a small subset and can be recomputed without shipping
// the whole player database to the renderer.
func (a *App) WindowClubPlayers() ([]any, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	meta := asObject(a.domainSnapshot["meta"])
	id := asFloat(meta["myClubId"])
	name := strings.ToLower(strings.TrimSpace(stringValue(meta["myClub"])))
	out := []any{}
	for _, player := range asRows(a.domainSnapshot["players"]) {
		matched := false
		if id > 0 && (asFloat(player["clubId"]) == id || asFloat(player["ownerClubId"]) == id) {
			matched = true
		} else if name != "" && (strings.ToLower(strings.TrimSpace(stringValue(player["club"]))) == name ||
			strings.ToLower(strings.TrimSpace(stringValue(player["ownerClub"]))) == name) {
			matched = true
		}
		if matched {
			out = append(out, player)
		}
	}
	return out, nil
}

// LoadDomainClubs returns the club catalog for the remote Clubs view. Club
// catalogs are small compared with the player database, and are read from
// SQLite so opening the Clubs tab never waits for the full player restore.
func (a *App) LoadDomainClubs() ([]any, error) {
	clubs, err := a.clubRows()
	if err != nil {
		return nil, err
	}
	out := make([]any, len(clubs))
	for i := range clubs {
		out[i] = clubs[i]
	}
	return out, nil
}

// WindowFacets returns the sidebar suggestion lists without sending rows.
func (a *App) WindowFacets(mode string) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	players := asRows(a.domainSnapshot["players"])
	rows := players
	if mode == "staff" {
		rows = asRows(a.domainSnapshot["staff"])
	}
	counts := map[string]int{}
	reputationSum := map[string]float64{}
	reputationCount := map[string]int{}
	roles := map[string]bool{}
	for _, row := range players {
		if division := strings.TrimSpace(stringValue(row["div"])); division != "" {
			counts[division]++
		}
	}
	for _, club := range asRows(a.domainSnapshot["clubs"]) {
		division := strings.TrimSpace(stringValue(club["div"]))
		if division == "" {
			continue
		}
		reputation, ok := domainNumber(club["reputation"])
		if !ok || reputation <= 0 {
			reputation, ok = domainNumber(club["worldReputation"])
		}
		if ok && reputation > 0 {
			reputationSum[division] += reputation
			reputationCount[division]++
		}
	}
	for _, row := range rows {
		if mode != "staff" {
			continue
		}
		for _, role := range asSlice(asObject(row["_domain"])["roleKeys"]) {
			if text := stringValue(role); text != "" {
				roles[text] = true
			}
		}
	}
	divisions := make([]any, 0, len(counts))
	for name, count := range counts {
		reputation := 0.0
		if reputationCount[name] > 0 {
			reputation = reputationSum[name] / float64(reputationCount[name])
		}
		divisions = append(divisions, object{
			"name": name, "playerCount": float64(count), "reputation": reputation,
		})
	}
	sort.Slice(divisions, func(i, j int) bool {
		left, right := asObject(divisions[i]), asObject(divisions[j])
		lr, rr := asFloat(left["reputation"]), asFloat(right["reputation"])
		if lr != rr {
			return lr > rr
		}
		lc, rc := asFloat(left["playerCount"]), asFloat(right["playerCount"])
		if lc != rc {
			return lc > rc
		}
		return strings.ToLower(stringValue(left["name"])) < strings.ToLower(stringValue(right["name"]))
	})
	activeNames := map[string]bool{}
	for _, club := range asRows(a.domainSnapshot["clubs"]) {
		if !clubHasFinanceData(club) {
			continue
		}
		if division := strings.TrimSpace(stringValue(club["div"])); division != "" {
			activeNames[division] = true
		}
	}
	activeDivisions := make([]any, 0, len(activeNames))
	for _, raw := range divisions {
		row := asObject(raw)
		if activeNames[stringValue(row["name"])] {
			activeDivisions = append(activeDivisions, raw)
		}
	}
	staffRoles := make([]any, 0, len(roles))
	for role := range roles {
		staffRoles = append(staffRoles, role)
	}
	sort.Slice(staffRoles, func(i, j int) bool { return stringValue(staffRoles[i]) < stringValue(staffRoles[j]) })
	return object{"divisions": divisions, "activeDivisions": activeDivisions, "staffRoles": staffRoles}, nil
}

func clubHasFinanceData(club object) bool {
	for _, key := range []string{"balance", "transferBudget", "wageBudget", "wageUsed", "corporateFacilities"} {
		if club[key] != nil {
			return true
		}
	}
	return false
}

// CalculateClubMeta evaluates the on-demand club averages entirely in Go so
// the Clubs view no longer needs the full player list in memory.
func (a *App) CalculateClubMeta(request object) (object, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	if a.domainSnapshot == nil {
		a.mu.RUnlock()
		return nil, errors.New("snapshot is not loaded")
	}
	meta := asObject(a.domainSnapshot["meta"])
	clubs := asRows(a.domainSnapshot["clubs"])
	players := asRows(a.domainSnapshot["players"])
	a.mu.RUnlock()

	threshold := clamp(valueOr(request["threshold"], 15), 1, 20)
	byKey := map[string]object{}
	for _, club := range clubs {
		byKey[clubKeyOf(club)] = club
	}
	results := object{}
	for _, rawKey := range asSlice(request["keys"]) {
		key := stringValue(rawKey)
		club := byKey[key]
		if club == nil {
			continue
		}
		name := stringValue(club["name"])
		id := asFloat(club["id"])
		var squad []object
		var sumMeta, sumPa, countMeta, countPa float64
		ids := []any{}
		for _, player := range players {
			matched := false
			if id > 0 && asFloat(player["clubId"]) == id {
				matched = true
			} else if name != "" && (foldDomain(stringValue(player["club"])) == foldDomain(name)) {
				matched = true
			}
			if !matched {
				continue
			}
			ids = append(ids, player["id"])
			squad = append(squad, player)
			domain := asObject(player["_domain"])
			if value, ok := domainNumber(domain["meta"]); ok {
				sumMeta += value
				countMeta++
			}
			if value, ok := domainNumber(domain["metaPa"]); ok {
				sumPa += value
				countPa++
			}
		}
		entry := object{"avgMeta": nil, "avgPaMeta": nil, "bestXi": nil}
		if countMeta > 0 {
			entry["avgMeta"] = sumMeta / countMeta
		}
		if countPa > 0 {
			entry["avgPaMeta"] = sumPa / countPa
		}
		if len(squad) >= 11 && request["calculateBestXi"] != false {
			best, _ := a.calculateClubBestXi(ids, club, meta, threshold)
			if best != nil && best["filled"] == float64(11) {
				entry["bestXi"] = best["average"]
			}
		}
		results[key] = entry
	}
	return results, nil
}

func clubKeyOf(club object) string {
	if id, ok := domainNumber(club["id"]); ok && id > 0 {
		return "id:" + strconv.FormatInt(int64(id), 10)
	}
	return "name:" + strings.ToLower(stringValue(club["name"]))
}

func (a *App) calculateClubBestXi(ids []any, club object, meta object, threshold float64) (object, error) {
	// Reuse the existing Best XI engine with auto formation detection.
	request := object{"threshold": threshold, "auto": true}
	if id, ok := domainNumber(club["id"]); ok && id > 0 {
		request["club"] = stringValue(club["name"])
	}
	result, err := a.CalculateBestXI(request)
	if err != nil {
		return nil, err
	}
	if lineup, ok := result["result"].(*domainLineupResult); ok && lineup != nil {
		return object{
			"filled":  float64(lineup.Filled),
			"average": lineup.Average,
		}, nil
	}
	return object{"filled": 0.0, "average": nil}, nil
}
