package main

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var positionRank = map[string]int{
	"GK": 0, "DR": 1, "DC": 2, "DL": 3, "WBR": 4, "WBL": 5, "DM": 6,
	"MR": 7, "MC": 8, "ML": 9, "AMR": 10, "AMC": 11, "AML": 12, "ST": 13,
}

func selectedNationFilter(filters object) func(object) bool {
	if filters["ukIrelandOnly"] != true && filters["overseasOnly"] != true {
		return nil
	}
	selected := map[string]bool{}
	for key, values := range nationGroupValues {
		if filters[key] == true {
			for _, value := range values {
				selected[strings.ToLower(value)] = true
			}
		}
	}
	return func(player object) bool {
		return anyNationality(player, func(value any) bool {
			if id, ok := domainNumber(value); ok {
				return selected[strconv.FormatFloat(id, 'f', -1, 64)]
			}
			return selected[strings.ToLower(strings.TrimSpace(stringValue(value)))]
		})
	}
}

type indexedDomainPlayer struct {
	player object
	id     any
	index  int
	value  any
	values []any
}

type domainSortRule struct {
	key string
	dir float64
}

// ApplyDomainFilters runs the active list query in Go and returns the matching
// player IDs in display order. The browser only maps those IDs to rendered rows.
func (a *App) ApplyDomainFilters(request object) ([]any, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	out, err := a.filterDomainRows(request)
	if err != nil {
		return nil, err
	}
	ids := make([]any, 0, len(out))
	for _, item := range out {
		ids = append(ids, item.id)
	}
	return ids, nil
}

// QueryRows is the SQLite/windowed replacement for shipping every player to
// the renderer. It runs the same filter/sort engine and returns only the
// requested slice plus the total count for the virtual scroller.
func (a *App) QueryRows(request object) (object, error) {
	offset := int(valueOr(request["offset"], 0))
	if offset < 0 {
		offset = 0
	}
	limit := int(valueOr(request["limit"], 200))
	if limit < 0 {
		limit = 0
	}
	if limit > 1000 {
		limit = 1000
	}
	a.mu.RLock()
	snapshotReady := a.domainSnapshot != nil
	a.mu.RUnlock()
	if !snapshotReady {
		if result, ok, err := fastWindowQuery(a, request, offset, limit); ok && err == nil {
			return result, nil
		}
	}
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	base := make(object, len(request))
	for key, value := range request {
		if key != "offset" && key != "limit" {
			base[key] = value
		}
	}
	a.mu.RLock()
	cacheKey := fmt.Sprintf("%d:%d:%s", a.dumpRevision, a.domainQueryEpoch, snapshotPresetFingerprint(base))
	a.mu.RUnlock()
	a.queryCacheMu.Lock()
	out, ok := a.queryCache[cacheKey]
	a.queryCacheMu.Unlock()
	if !ok {
		var err error
		out, err = a.filterDomainRows(request)
		if err != nil {
			return nil, err
		}
		a.queryCacheMu.Lock()
		if a.queryCache == nil {
			a.queryCache = map[string][]indexedDomainPlayer{}
		}
		if _, exists := a.queryCache[cacheKey]; !exists {
			a.queryCache[cacheKey] = out
			a.queryCacheOrder = append(a.queryCacheOrder, cacheKey)
			for len(a.queryCacheOrder) > 6 {
				oldest := a.queryCacheOrder[0]
				a.queryCacheOrder = a.queryCacheOrder[1:]
				delete(a.queryCache, oldest)
			}
		}
		a.queryCacheMu.Unlock()
	}
	if offset > len(out) {
		offset = len(out)
	}
	end := min(offset+limit, len(out))
	rows := make([]any, 0, end-offset)
	for _, item := range out[offset:end] {
		rows = append(rows, item.player)
	}
	return object{"total": len(out), "offset": offset, "rows": rows}, nil
}

func (a *App) filterDomainRows(request object) ([]indexedDomainPlayer, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	locked := true
	defer func() {
		if locked {
			a.mu.RUnlock()
		}
	}()
	if a.domainSnapshot == nil {
		return nil, fmt.Errorf("snapshot is not loaded")
	}
	meta := asObject(a.domainSnapshot["meta"])
	filters := asObject(request["filters"])
	if filters == nil {
		filters = object{}
	}
	mode := stringValue(request["mode"])
	rows := asRows(a.domainSnapshot["players"])
	isStaff := mode == "staff"
	isShortlist := mode == "shortlist"
	isMyPlayer := mode == "myplayer"
	if isStaff {
		rows = asRows(a.domainSnapshot["staff"])
	}
	shortlist := make(map[string]bool)
	for _, value := range asSlice(request["shortlist"]) {
		shortlist[idKey(value)] = true
	}
	interestTrials := asObject(request["interestTrials"])
	checkTransfer := !isStaff && !isMyPlayer && len(interestTrials) > 0 && filters["interestInTransfer"] == true
	checkLoan := !isStaff && !isMyPlayer && len(interestTrials) > 0 && filters["interestInLoan"] == true
	history := asObject(request["history"])
	historyMap := asObject(history["map"])
	if historyMap == nil {
		historyMap = a.domainHistory
	}
	historyRefIndex := asFloat(history["refIdx"])
	historyAvailable := history["enabled"] == true
	hideCapa := request["hideCapa"] == true
	wantMeta := !isStaff && activeMetaRange(filters, "meta")
	wantMetaPa := !isStaff && !hideCapa && activeMetaRange(filters, "metaPa")
	sortKey := stringValue(request["sortKey"])
	sortDirection := asFloat(request["sortDir"])
	if sortDirection == 0 {
		sortDirection = -1
	}

	search := foldDomain(strings.TrimSpace(stringValue(filters["search"])))
	nation := foldDomain(strings.TrimSpace(stringValue(filters["nat"])))
	matchesNation := selectedNationFilter(filters)
	division := foldDomain(strings.TrimSpace(stringValue(filters["div"])))
	positionFilter := stringSet(asSlice(filters["pos"]))
	threshold := clamp(parseIntDefault(filters["posMinProf"], 15), 1, 20)
	myClubOnly := !isStaff && (filters["myClubOnly"] == true || isMyPlayer)
	myClub := foldDomain(stringValue(meta["myClub"]))
	myClubID := asFloat(meta["myClubId"])
	myTeams := stringSet(asSlice(request["myPlayerTeamFilter"]))
	if len(myTeams) == 0 {
		myTeams["first"] = true
	}
	selectedInterest := ""
	if !isStaff && stringValue(filters["gameInterest"]) != "" {
		selectedInterest = stringValue(filters["gameInterest"])
	}
	gender := ""
	if !isStaff {
		gender = stringValue(filters["gender"])
		if gender == "" {
			switch stringValue(request["genderPreference"]) {
			case "men":
				gender = "m"
			case "women":
				gender = "v"
			}
		}
	}
	expiry := stringValue(filters["contractExpiry"])
	if expiry == "" && strings.HasPrefix(stringValue(filters["contract"]), "exp") {
		expiry = stringValue(filters["contract"])
	}
	contractMax := 0.0
	types := asSlice(filters["contractTypes"])
	nonContract := containsString(types, "non-contract")
	expired := containsString(types, "expired")
	switch expiry {
	case "exp1":
		contractMax = 1
	case "exp3":
		contractMax = 3
	case "exp6":
		contractMax = 6
	case "exp12":
		contractMax = 12
	}

	ownPlayers := []object{}
	if isMyPlayer {
		for _, player := range rows {
			if matchesMyClub(player, meta, myClubID, myClub) {
				ownPlayers = append(ownPlayers, player)
			}
		}
	}
	hasKnownMyPlayerTeam := false
	for _, player := range ownPlayers {
		if squadTeamGroup(player, meta) != "" {
			hasKnownMyPlayerTeam = true
			break
		}
	}

	out := make([]indexedDomainPlayer, 0, len(rows))
	for _, player := range rows {
		name := strings.TrimSpace(stringValue(player["name"]))
		if name == "" || name == "?" {
			continue
		}
		id := idKey(player["id"])
		if !isStaff && stringValue(player["club"]) == "" &&
			asFloat(player["worldRep"]) == 65535 && !shortlist[id] {
			continue
		}
		if !isStaff && (filters["shortlistOnly"] == true || isShortlist) && !shortlist[id] {
			continue
		}
		if historyAvailable && filters["newOnly"] == true {
			point := asSlice(historyMap[id])
			if len(point) < 5 || point[4] == nil || asFloat(point[4]) <= historyRefIndex {
				continue
			}
		}
		if search != "" && !strings.Contains(foldDomain(stringValue(player["name"])+"\x00"+stringValue(player["club"])), search) {
			continue
		}
		age, hasAge := domainNumber(asObject(player["_domain"])["age"])
		if !hasAge {
			age, hasAge = domainNumber(player["age"])
		}
		if hasAge && (age < valueOr(filters["ageMin"], 0) || age > valueOr(filters["ageMax"], 99)) {
			continue
		}
		ca := asFloat(player["ca"])
		if ca < valueOr(filters["caMin"], 0) || ca > valueOr(filters["caMax"], 999) {
			continue
		}
		pa := asFloat(player["pa"])
		if pa < valueOr(filters["paMin"], 0) || pa > valueOr(filters["paMax"], 999) {
			continue
		}
		if !isStaff && (valueOr(filters["heightMin"], 0) > 0 || valueOr(filters["heightMax"], 999) < 999) &&
			!matchesOptionalRange(player["height"], filters["heightMin"], filters["heightMax"], 0, 999) {
			continue
		}
		if !isStaff && !matchesOptionalRange(player["value"], filters["valueMin"], filters["valueMax"], 0, math.Inf(1)) {
			continue
		}
		if !isStaff && !matchesOptionalRange(player["fee"], filters["feeMin"], filters["feeMax"], 0, math.Inf(1)) {
			continue
		}
		if !matchesOptionalRange(player["wage"], filters["wageMin"], filters["wageMax"], 0, math.Inf(1)) {
			continue
		}
		if !isStaff {
			foot := strings.ToLower(strings.TrimSpace(stringValue(player["foot"])))
			switch stringValue(filters["foot"]) {
			case "left":
				if foot != "left" && foot != "links" && foot != "both" && foot != "beide" {
					continue
				}
			case "right":
				if foot != "right" && foot != "rechts" && foot != "both" && foot != "beide" {
					continue
				}
			case "both":
				if foot != "both" && foot != "beide" {
					continue
				}
			}
			attributes := asObject(player["attrs"])
			matchesAttributes := true
			for _, raw := range asSlice(filters["advF"]) {
				criterion := asObject(raw)
				key := stringValue(criterion["k"])
				value := attributes[key]
				if value == nil && key != "" {
					value = player[strings.ToLower(key[:1])+key[1:]]
				}
				if key == "" || !matchesOptionalRange(value, criterion["min"], criterion["max"], 0, 20) {
					matchesAttributes = false
					break
				}
			}
			if !matchesAttributes {
				continue
			}
		}
		domain := asObject(player["_domain"])
		if wantMeta {
			score, ok := queryScore(domain, "meta", stringValue(request["metaViewPos"]))
			if !ok || !matchesOptionalRange(score, filters["metaMin"], filters["metaMax"], math.Inf(-1), math.Inf(1)) {
				continue
			}
		}
		if wantMetaPa {
			score, ok := queryScore(domain, "metaPa", stringValue(request["metaViewPos"]))
			if !ok || !matchesOptionalRange(score, filters["metaPaMin"], filters["metaPaMax"], math.Inf(-1), math.Inf(1)) {
				continue
			}
		}
		point := asSlice(historyMap[id])
		growth, hasGrowth := historyGrowth(player, point)
		if !isStaff && historyAvailable && (filters["growthMin"] != nil || filters["growthMax"] != nil) {
			if !hasGrowth {
				continue
			}
			if minimum, ok := domainNumber(filters["growthMin"]); ok && growth < minimum {
				continue
			}
			if maximum, ok := domainNumber(filters["growthMax"]); ok && growth > maximum {
				continue
			}
		}
		if nation != "" {
			natText := strings.Join(stringValues(asSlice(player["nat"])), " ") + " " + stringValue(domain["nationLabel"])
			if !strings.Contains(foldDomain(natText), nation) {
				continue
			}
		}
		if division != "" && !strings.Contains(foldDomain(stringValue(player["div"])), division) {
			continue
		}
		if filters["freeOnly"] == true && domain["free"] != true {
			continue
		}
		if filters["listedOnly"] == true && player["listed"] != true && player["loanListed"] != true {
			continue
		}
		if filters["setForReleaseOnly"] == true && player["setForRelease"] != true {
			continue
		}
		if filters["notForSaleOnly"] == true && player["notForSale"] != true {
			continue
		}
		if !isStaff {
			switch stringValue(filters["loanStatus"]) {
			case "loan":
				if !isOnLoan(player) {
					continue
				}
			case "notLoan":
				if isOnLoan(player) {
					continue
				}
			}
		}
		if checkTransfer || checkLoan {
			row := asObject(interestTrials[id])
			if !(checkTransfer && interestLabel(stringValue(row["transfer"])) == "Interested") &&
				!(checkLoan && interestLabel(stringValue(row["loan"])) == "Interested") {
				continue
			}
		}
		if selectedInterest != "" {
			personInterest := asObject(interestTrials[id])
			value := stringValue(personInterest[stringValue(request["interestKind"])])
			if interestLabel(value) != selectedInterest {
				continue
			}
		}
		if matchesNation != nil && !matchesNation(player) {
			continue
		}
		if filters["euOnly"] == true && domain["eu"] != true {
			continue
		}
		if gender == "m" && asFloat(player["gender"]) == 1 {
			continue
		}
		if gender == "v" && asFloat(player["gender"]) != 1 {
			continue
		}
		switch stringValue(filters["transferStatus"]) {
		case "sale":
			if player["listed"] != true {
				continue
			}
		case "loan":
			if player["loanListed"] != true {
				continue
			}
		case "any":
			if player["listed"] != true && player["loanListed"] != true {
				continue
			}
		}
		if stringValue(filters["contract"]) == "free" && domain["free"] != true {
			continue
		}
		if (nonContract || expired) && !(nonContract && player["contractType"] == "non-contract") {
			if months, ok := domainNumber(domain["monthsUntil"]); !expired || !ok || months >= 0 {
				continue
			}
		}
		if contractMax > 0 || expiry == "expired" {
			months, ok := domainNumber(domain["monthsUntil"])
			if !ok || (expiry == "expired" && months >= 0) || (expiry != "expired" && (months < 0 || months > contractMax)) {
				continue
			}
		}
		if isStaff && stringValue(filters["staffRole"]) != "" && !containsString(asSlice(domain["roleKeys"]), stringValue(filters["staffRole"])) {
			continue
		}
		if isStaff && filters["recruitableOnly"] == true && domain["recruitable"] != true {
			continue
		}
		if myClubOnly && !matchesMyClub(player, meta, myClubID, myClub) {
			continue
		}
		if isMyPlayer {
			group := squadTeamGroup(player, meta)
			if group == "" {
				if hasKnownMyPlayerTeam || !myTeams["first"] {
					continue
				}
			} else if !myTeams[group] {
				continue
			}
		}
		if len(positionFilter) > 0 && !matchesPositions(player, positionFilter, threshold) {
			continue
		}
		out = append(out, indexedDomainPlayer{player: player, id: player["id"]})
	}

	if sortKey != "sl" && sortKey != "" {
		rules := []domainSortRule{{key: sortKey, dir: sortDirection}}
		for _, raw := range asSlice(request["secondarySorts"]) {
			rule := asObject(raw)
			if key := stringValue(rule["key"]); key != "" && key != "sl" {
				dir := asFloat(rule["dir"])
				if dir == 0 {
					dir = -1
				}
				rules = append(rules, domainSortRule{key: key, dir: dir})
			}
		}
		for i := range out {
			out[i].values = make([]any, len(rules))
			for j, rule := range rules {
				out[i].values[j] = playerSortValue(out[i].player, rule.key, request, historyMap)
			}
		}
		// Sorting uses captured scalar values only. Detail/history updates need not
		// wait for a full-world sort to finish.
		a.mu.RUnlock()
		locked = false
		sort.SliceStable(out, func(i, j int) bool {
			for k, rule := range rules {
				left, right := out[i].values[k], out[j].values[k]
				if isEmptyValue(left) && isEmptyValue(right) {
					continue
				}
				if isEmptyValue(left) {
					return false
				}
				if isEmptyValue(right) {
					return true
				}
				comparison := compareDomainValues(left, right)
				if comparison != 0 {
					return float64(comparison)*rule.dir < 0
				}
			}
			return false
		})
	} else {
		// Shortlist order (or no primary sort) keeps snapshot order.
		a.mu.RUnlock()
		locked = false
	}
	return out, nil
}

func activeMetaRange(filters object, key string) bool {
	min, hasMin := domainNumber(filters[key+"Min"])
	max, hasMax := domainNumber(filters[key+"Max"])
	// Older clients sent 0 and 99 together for an untouched range.
	return (hasMin || hasMax) && !(hasMin && hasMax && min == 0 && max == 99 && filters["openMetaBounds"] != true)
}

func matchesOptionalRange(value, minimum, maximum any, defaultMin, defaultMax float64) bool {
	if minimum == nil && maximum == nil {
		return true
	}
	min := defaultMin
	max := defaultMax
	if n, ok := domainNumber(minimum); ok {
		min = n
	}
	if n, ok := domainNumber(maximum); ok {
		max = n
	}
	number, ok := domainNumber(value)
	return ok && number >= min && number <= max
}

func historyGrowth(player object, point []any) (float64, bool) {
	if len(point) == 0 || point[0] == nil {
		return 0, false
	}
	base, ok := domainNumber(point[0])
	if !ok || base < 40 {
		return 0, false
	}
	return asFloat(player["ca"]) - base, true
}

func matchesMyClub(player, meta object, myClubID float64, myClub string) bool {
	if meta["myClubGender"] != nil && asFloat(player["gender"]) != asFloat(meta["myClubGender"]) {
		return false
	}
	if myClubID > 0 {
		ids := []any{player["clubId"], player["ownerClubId"]}
		hasID := false
		for _, value := range ids {
			id, ok := domainNumber(value)
			if ok && id > 0 {
				hasID = true
				if id == myClubID {
					return true
				}
			}
		}
		if hasID {
			return false
		}
	}
	if myClub == "" {
		myClub = foldDomain(stringValue(meta["myClub"]))
	}
	return myClub != "" && (foldDomain(stringValue(player["club"])) == myClub ||
		foldDomain(stringValue(player["ownerClub"])) == myClub)
}

func squadTeamGroup(player, meta object) string {
	if owner := foldDomain(stringValue(player["ownerClub"])); owner != "" &&
		owner == foldDomain(stringValue(meta["myClub"])) && owner != foldDomain(stringValue(player["club"])) &&
		player["ownerTeamType"] != nil {
		return stringValue(teamGroup(player["ownerTeamType"]))
	}
	if group := playerTeamGroup(player); group != nil {
		return stringValue(group)
	}
	return stringValue(asObject(player["_domain"])["teamGroup"])
}

func matchesPositions(player object, filter map[string]bool, threshold float64) bool {
	proficiency := asObject(player["posProficiency"])
	if len(proficiency) > 0 {
		for pos := range filter {
			value, ok := domainNumber(proficiency[pos])
			if ok && value >= threshold {
				return true
			}
		}
		return false
	}
	for _, value := range asSlice(player["posArr"]) {
		if filter[stringValue(value)] {
			return true
		}
	}
	return false
}

func playerSortValue(player object, key string, request object, history map[string]any) any {
	domain := asObject(player["_domain"])
	switch key {
	case "name":
		return valueOrText(player["name"], "")
	case "age":
		return firstDomain(domain["age"], player["age"])
	case "ca", "pa", "value", "wage", "height", "fee":
		return player[key]
	case "pos":
		return bestPositionRank(player, valueOr(asObject(request["filters"])["posMinProf"], 15))
	case "club":
		return domain["clubLabel"]
	case "nat":
		return domain["nationLabel"]
	case "eu":
		if domain["eu"] == true {
			return 1.0
		}
		return 0.0
	case "meta_pos":
		if value := stringValue(domain["metaPosition"]); value != "" {
			return value
		}
	case "bestXi":
		if ranks := asObject(request["bestXiSortRanks"]); ranks != nil {
			if rank, ok := domainNumber(ranks[idKey(player["id"])]); ok {
				return rank
			}
		}
	case "meta":
		score, ok := queryScore(domain, "meta", stringValue(request["metaViewPos"]))
		if ok {
			return score
		}
	case "metapa":
		score, ok := queryScore(domain, "metaPa", stringValue(request["metaViewPos"]))
		if ok {
			return score
		}
	case "foot":
		if value := stringValue(player["foot"]); value != "" {
			return value
		}
	case "expires":
		if value := stringValue(player["expires"]); value != "" {
			return value
		}
	case "status":
		return strings.Join(stringValues(asSlice(domain["statusFlags"])), ", ")
	case "growth":
		if value, ok := historyGrowth(player, asSlice(history[idKey(player["id"])])); ok {
			return value
		}
	case "valueBefore":
		point := asSlice(history[idKey(player["id"])])
		if len(point) > 2 {
			if value, ok := domainNumber(point[2]); ok {
				return value
			}
		}
		return player["value"]
	}
	return nil
}

func bestPositionRank(player object, threshold any) int {
	minimum := asFloat(threshold)
	proficiency := asObject(player["posProficiency"])
	if len(proficiency) > 0 {
		best := 99
		hasPassing := false
		for pos, raw := range proficiency {
			rank, known := positionRank[pos]
			value, valid := domainNumber(raw)
			if !known || !valid || value < minimum {
				continue
			}
			hasPassing = true
			if rank < best {
				best = rank
			}
		}
		if hasPassing {
			return best
		}
		bestValue, bestPos := math.Inf(-1), 99
		for pos, raw := range proficiency {
			value, valid := domainNumber(raw)
			rank, known := positionRank[pos]
			if valid && known && value > bestValue {
				bestValue, bestPos = value, rank
			}
		}
		return bestPos
	}
	best := 99
	for _, value := range asSlice(player["posArr"]) {
		if rank, ok := positionRank[stringValue(value)]; ok && rank < best {
			best = rank
		}
	}
	return best
}

func queryScore(domain object, key, position string) (float64, bool) {
	if domain == nil {
		return 0, false
	}
	if position != "" {
		if scores, ok := domain[key+"ByPosition"].(map[string]float64); ok {
			score, found := scores[position]
			return score, found
		}
		return domainNumber(asObject(domain[key+"ByPosition"])[position])
	}
	return domainNumber(domain[key])
}

func interestLabel(value string) string {
	levels := []string{"Not interested", "Low interest", "Persuadable", "Interested"}
	if value == "" {
		return "Unavailable"
	}
	if value == "Below -10000" {
		return levels[0]
	}
	if value == "Already at club" {
		return value
	}
	if !strings.HasPrefix(value, "Passed ") {
		return "Unavailable"
	}
	threshold, err := strconv.Atoi(strings.TrimPrefix(value, "Passed "))
	if err != nil {
		return "Unavailable"
	}
	if threshold < -10000 || threshold != -10000 && threshold != -2000 && threshold != 0 && threshold != 5000 && threshold != 10000 && threshold != 30000 {
		return "Unavailable"
	}
	switch {
	case threshold >= 10000:
		return levels[3]
	case threshold >= 5000:
		return levels[2]
	default:
		return levels[1]
	}
}

func foldDomain(value string) string {
	decomposed := norm.NFD.String(strings.ToLower(value))
	var out strings.Builder
	for _, r := range decomposed {
		if !unicode.Is(unicode.Mn, r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func compareDomainValues(left, right any) int {
	leftNumber, leftIsNumber := domainNumber(left)
	rightNumber, rightIsNumber := domainNumber(right)
	if leftIsNumber && rightIsNumber {
		switch {
		case leftNumber < rightNumber:
			return -1
		case leftNumber > rightNumber:
			return 1
		default:
			return 0
		}
	}
	return strings.Compare(strings.ToLower(fmt.Sprint(left)), strings.ToLower(fmt.Sprint(right)))
}

func isEmptyValue(value any) bool {
	return value == nil || value == ""
}

func firstDomain(first, fallback any) any {
	if first != nil {
		return first
	}
	return fallback
}

func valueOrText(value any, fallback string) any {
	if value == nil || value == "" {
		return fallback
	}
	return value
}

func valueOr(value any, fallback float64) float64 {
	if number, ok := domainNumber(value); ok {
		return number
	}
	return fallback
}

func parseIntDefault(value any, fallback float64) float64 {
	if text, ok := value.(string); ok {
		parsed, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64)
		if err == nil {
			return float64(parsed)
		}
		return fallback
	}
	if number, ok := domainNumber(value); ok {
		return math.Trunc(number)
	}
	return fallback
}

func stringSet(values []any) map[string]bool {
	result := map[string]bool{}
	for _, value := range values {
		if text := stringValue(value); text != "" {
			result[text] = true
		}
	}
	return result
}

func stringValues(values []any) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		if text := stringValue(value); text != "" {
			result = append(result, text)
		} else if id, ok := domainNumber(value); ok {
			result = append(result, strconv.FormatInt(int64(id), 10))
		}
	}
	return result
}

func containsString(values []any, target string) bool {
	for _, value := range values {
		if stringValue(value) == target {
			return true
		}
	}
	return false
}

func idKey(value any) string {
	if number, ok := domainNumber(value); ok {
		return strconv.FormatInt(int64(number), 10)
	}
	return stringValue(value)
}

func contractExpiration(expires string) time.Time {
	date, _ := time.Parse("2006-01-02", expires)
	return date
}
