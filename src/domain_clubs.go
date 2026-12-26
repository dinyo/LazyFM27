package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// FilterDomainClubs applies the Club view's text and numeric range filters.
// The club catalog comes from SQLite (see App.clubRows), so this never waits
// for the full player/staff snapshot restore.
func (a *App) FilterDomainClubs(request object) ([]any, error) {
	a.mu.RLock()
	cacheKey := fmt.Sprintf("%d:%d:%s", a.dumpRevision, a.domainQueryEpoch, snapshotPresetFingerprint(request))
	a.mu.RUnlock()
	a.clubCacheMu.Lock()
	if cached := a.clubOrderCache[cacheKey]; cached != nil {
		a.clubCacheMu.Unlock()
		return cached, nil
	}
	a.clubCacheMu.Unlock()
	clubs, err := a.clubRows()
	if err != nil {
		return nil, err
	}
	filters := asObject(request["filters"])
	ranges := asObject(filters["ranges"])
	name := strings.ToLower(strings.TrimSpace(stringValue(filters["name"])))
	nation := strings.ToLower(strings.TrimSpace(stringValue(filters["nation"])))
	division := strings.ToLower(strings.TrimSpace(stringValue(filters["division"])))
	filtered := []object{}
	for _, club := range clubs {
		if name != "" && !strings.Contains(strings.ToLower(stringValue(club["name"])), name) {
			continue
		}
		if nation != "" && !strings.Contains(strings.ToLower(clubNationValue(club)), nation) {
			continue
		}
		clubDivision := firstString(club["div"], club["league"])
		if division != "" && !strings.Contains(strings.ToLower(clubDivision), division) {
			continue
		}
		matches := true
		for key, rawRange := range ranges {
			rangeValue := asObject(rawRange)
			minimum, hasMinimum, validMinimum := parseClubBound(rangeValue["min"])
			maximum, hasMaximum, validMaximum := parseClubBound(rangeValue["max"])
			if !validMinimum || !validMaximum {
				matches = false
				break
			}
			if !hasMinimum && !hasMaximum {
				continue
			}
			value, ok := domainNumber(clubColumnValue(club, key))
			if !ok || hasMinimum && value < minimum || hasMaximum && value > maximum {
				matches = false
				break
			}
		}
		if matches {
			filtered = append(filtered, club)
		}
	}
	sortKey := stringValue(request["sortKey"])
	if sortKey != "" {
		direction := asFloat(request["sortDir"])
		if direction == 0 {
			direction = 1
		}
		indexed := make([]indexedDomainPlayer, len(filtered))
		for index, club := range filtered {
			indexed[index] = indexedDomainPlayer{
				player: club, index: index, value: clubColumnValue(club, sortKey),
			}
		}
		sort.SliceStable(indexed, func(i, j int) bool {
			left, right := indexed[i].value, indexed[j].value
			if isEmptyValue(left) {
				return false
			}
			if isEmptyValue(right) {
				return true
			}
			comparison := compareClubValues(left, right)
			if comparison == 0 {
				return indexed[i].index < indexed[j].index
			}
			return float64(comparison)*direction < 0
		})
		filtered = make([]object, len(indexed))
		for index, row := range indexed {
			filtered[index] = row.player
		}
	}
	result := make([]any, 0, len(filtered))
	for _, club := range filtered {
		if id, ok := domainNumber(club["id"]); ok && id > 0 {
			result = append(result, "id:"+strconv.FormatInt(int64(id), 10))
		} else {
			result = append(result, "name:"+strings.ToLower(stringValue(club["name"])))
		}
	}
	a.clubCacheMu.Lock()
	if a.clubOrderCache == nil {
		a.clubOrderCache = map[string][]any{}
	}
	if _, exists := a.clubOrderCache[cacheKey]; !exists {
		a.clubOrderCache[cacheKey] = result
		a.clubOrderOrder = append(a.clubOrderOrder, cacheKey)
		for len(a.clubOrderOrder) > 8 {
			oldest := a.clubOrderOrder[0]
			a.clubOrderOrder = a.clubOrderOrder[1:]
			delete(a.clubOrderCache, oldest)
		}
	}
	a.clubCacheMu.Unlock()
	return result, nil
}

// DomainClubFacets returns the club filter options derived from the loaded dump.
func (a *App) DomainClubFacets() (object, error) {
	a.mu.RLock()
	facetKey := fmt.Sprintf("%d:%d", a.dumpRevision, a.domainQueryEpoch)
	a.mu.RUnlock()
	a.clubCacheMu.Lock()
	if a.clubFacetsCache != nil && a.clubFacetsKey == facetKey {
		cached := a.clubFacetsCache
		a.clubCacheMu.Unlock()
		return cached, nil
	}
	a.clubCacheMu.Unlock()
	clubs, err := a.clubRows()
	if err != nil {
		return nil, err
	}
	nations := map[string]bool{}
	divisions := map[string]bool{}
	for _, club := range clubs {
		if nation := clubNationValue(club); nation != "" {
			nations[nation] = true
		}
		if division := firstString(club["div"], club["league"]); division != "" {
			divisions[division] = true
		}
	}
	nationList := sortedDomainKeys(nations)
	divisionList := sortedDomainKeys(divisions)

	// Active divisions come from SQLite when the full snapshot has not been
	// restored yet; scanning 47k in-memory players for a facet list is waste.
	activeCounts := map[string]int{}
	if counts, err := a.clubActiveDivisions(); err == nil && len(counts) > 0 {
		for division, count := range counts {
			activeCounts[division] = count
		}
	} else {
		a.mu.RLock()
		players := asRows(a.domainSnapshot["players"])
		a.mu.RUnlock()
		for _, player := range players {
			division := strings.TrimSpace(stringValue(player["div"]))
			if division != "" {
				activeCounts[division]++
			}
		}
	}
	activeDivisions := make([]string, 0, len(activeCounts))
	for division := range activeCounts {
		activeDivisions = append(activeDivisions, division)
	}
	sort.Slice(activeDivisions, func(i, j int) bool {
		left, right := activeDivisions[i], activeDivisions[j]
		if activeCounts[left] != activeCounts[right] {
			return activeCounts[left] > activeCounts[right]
		}
		return strings.Compare(strings.ToLower(left), strings.ToLower(right)) < 0
	})
	result := object{
		"nations": nationList, "divisions": divisionList, "activeDivisions": activeDivisions,
	}
	a.clubCacheMu.Lock()
	a.clubFacetsKey = facetKey
	a.clubFacetsCache = result
	a.clubCacheMu.Unlock()
	return result, nil
}

func sortedDomainKeys(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func compareClubValues(left, right any) int {
	return compareNaturalDomainValues(left, right)
}

func compareNaturalDomainValues(left, right any) int {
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
	return compareNaturalText(strings.ToLower(stringValue(left)), strings.ToLower(stringValue(right)))
}

func compareNaturalText(left, right string) int {
	for i, j := 0, 0; i < len(left) && j < len(right); {
		leftDigit, rightDigit := left[i] >= '0' && left[i] <= '9', right[j] >= '0' && right[j] <= '9'
		if leftDigit && rightDigit {
			leftEnd, rightEnd := i, j
			for leftEnd < len(left) && left[leftEnd] >= '0' && left[leftEnd] <= '9' {
				leftEnd++
			}
			for rightEnd < len(right) && right[rightEnd] >= '0' && right[rightEnd] <= '9' {
				rightEnd++
			}
			leftDigits, rightDigits := strings.TrimLeft(left[i:leftEnd], "0"), strings.TrimLeft(right[j:rightEnd], "0")
			if len(leftDigits) < len(rightDigits) {
				return -1
			}
			if len(leftDigits) > len(rightDigits) {
				return 1
			}
			if order := strings.Compare(leftDigits, rightDigits); order != 0 {
				return order
			}
			i, j = leftEnd, rightEnd
			continue
		}
		if left[i] < right[j] {
			return -1
		}
		if left[i] > right[j] {
			return 1
		}
		i++
		j++
	}
	switch {
	case len(left) < len(right):
		return -1
	case len(left) > len(right):
		return 1
	default:
		return 0
	}
}

func parseClubBound(raw any) (float64, bool, bool) {
	value := strings.TrimSpace(stringValue(raw))
	if value == "" {
		return 0, false, true
	}
	number, err := strconv.ParseFloat(value, 64)
	return number, true, err == nil
}

func firstString(values ...any) string {
	for _, value := range values {
		if text := stringValue(value); text != "" {
			return text
		}
	}
	return ""
}

func clubColumnValue(club object, key string) any {
	switch key {
	case "name":
		return club["name"]
	case "nation":
		return clubNationValue(club)
	case "division":
		return firstClubValue(club["div"], club["league"])
	case "reputation":
		return firstClubValue(club["reputation"], club["rep"])
	case "balance":
		return firstClubValue(club["balance"], club["clubBalance"], club["club_balance"])
	case "transferBudget":
		return firstClubValue(club["transferBudget"], club["transfer_budget"])
	case "allocatedTransferBudget":
		return firstClubValue(club["allocatedTransferBudget"], club["allocated_transfer_budget"])
	case "remainingTransfer":
		return firstClubValue(
			club["remainingTransfer"], club["transferRemaining"], club["transferBudgetRemaining"],
			club["remainingTransferBudget"], club["remaining_transfer"],
		)
	case "wageBudget":
		return firstClubValue(club["wageBudget"], club["wage_budget"])
	case "wageUsed":
		if value := firstClubValue(club["wageUsed"], club["wage_used"]); value != nil {
			return value
		}
		budget, budgetOK := domainNumber(firstClubValue(club["wageBudget"], club["wage_budget"]))
		remaining, remainingOK := domainNumber(firstClubValue(
			club["remainingWage"], club["wageRemaining"], club["wageBudgetRemaining"],
			club["remainingWageBudget"], club["remaining_wage"],
		))
		if budgetOK && remainingOK {
			return budget - remaining
		}
	case "trainingFacilities":
		return firstClubValue(club["trainingFacilities"], club["trainingFacility"], club["trainingFac"], club["training_facilities"])
	case "youthTrainingFacilities":
		return firstClubValue(club["youthTrainingFacilities"], club["youthTrainingFacility"], club["youthFacilities"], club["youth_training_facilities"])
	case "juniorCoaching":
		return firstClubValue(club["juniorCoaching"], club["junior_coaching"])
	case "youthRecruitment":
		return firstClubValue(club["youthRecruitment"], club["youthRecruitmentNet"], club["youthRecruitmentNetwork"], club["youth_recruitment"])
	case "corporateFacilities":
		return firstClubValue(club["corporateFacilities"], club["corporateFacility"], club["corporate_facilities"])
	}
	return nil
}

var knownClubNations = map[string]string{
	"argentina": "Argentina", "australia": "Australia", "austria": "Austria",
	"belgium": "Belgium", "brazil": "Brazil", "canada": "Canada", "chile": "Chile",
	"china": "China", "colombia": "Colombia", "croatia": "Croatia", "cyprus": "Cyprus",
	"czechia": "Czechia", "denmark": "Denmark", "england": "England", "finland": "Finland",
	"france": "France", "germany": "Germany", "greece": "Greece", "hungary": "Hungary",
	"iceland": "Iceland", "india": "India", "indonesia": "Indonesia", "ireland": "Ireland",
	"israel": "Israel", "italy": "Italy", "japan": "Japan", "mexico": "Mexico",
	"netherlands": "Netherlands", "northern ireland": "Northern Ireland", "norway": "Norway",
	"poland": "Poland", "portugal": "Portugal", "romania": "Romania", "saudi arabia": "Saudi Arabia",
	"scotland": "Scotland", "serbia": "Serbia", "south africa": "South Africa",
	"south korea": "South Korea", "spain": "Spain", "sweden": "Sweden", "switzerland": "Switzerland",
	"turkey": "Turkey", "ukraine": "Ukraine", "united arab emirates": "United Arab Emirates",
	"united states": "United States", "uruguay": "Uruguay", "wales": "Wales",
}

func clubNationValue(club object) string {
	if nation := strings.TrimSpace(stringValue(club["nation"])); nation != "" {
		return nation
	}
	division := firstString(club["div"], club["league"])
	parts := strings.FieldsFunc(strings.ToLower(division), func(r rune) bool {
		return strings.ContainsRune(":;,|/()[]–—-", r)
	})
	for _, part := range parts {
		if nation := knownClubNations[strings.TrimSpace(part)]; nation != "" {
			return nation
		}
	}
	return ""
}

func enrichDomainClubs(dump object) {
	for _, club := range asRows(dump["clubs"]) {
		values := object{}
		for _, key := range []string{
			"reputation", "balance", "transferBudget", "allocatedTransferBudget",
			"remainingTransfer", "wageBudget", "wageUsed", "trainingFacilities",
			"youthTrainingFacilities", "juniorCoaching", "youthRecruitment",
			"corporateFacilities",
		} {
			value, ok := domainNumber(clubColumnValue(club, key))
			if ok {
				values[key] = value
			} else {
				values[key] = nil
			}
		}
		club["_domain"] = object{
			"financeReady": true,
			"columnValues": values,
			"wageUsed":     values["wageUsed"],
		}
	}
}

func firstClubValue(values ...any) any {
	for _, value := range values {
		if value != nil && value != "" {
			return value
		}
	}
	return nil
}
