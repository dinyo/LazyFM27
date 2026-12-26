package main

import (
	"errors"
	"sort"
)

// A color band needs only its lowest qualifying score. Keep the full list
// available for callers that don't request percentile boundaries.
func (a *App) DomainRankValues(request object) ([]float64, error) {
	if err := a.waitDomainSnapshot(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.domainSnapshot == nil {
		return nil, errors.New("snapshot is not loaded")
	}
	population := asRows(a.domainSnapshot["players"])
	if stringValue(request["population"]) == "staff" {
		population = asRows(a.domainSnapshot["staff"])
	}
	metric := stringValue(request["metric"])
	position := stringValue(request["position"])
	values := make([]float64, 0, len(population))
	for _, player := range population {
		var value float64
		var ok bool
		switch metric {
		case "ca", "pa":
			value, ok = domainNumber(player[metric])
		case "meta":
			value, ok = queryScore(asObject(player["_domain"]), "meta", position)
		case "metapa":
			value, ok = queryScore(asObject(player["_domain"]), "metaPa", position)
		default:
			return nil, errors.New("unsupported ranking metric")
		}
		if ok {
			values = append(values, value)
		}
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(values)))
	if bands := asSlice(request["bands"]); len(bands) > 0 && len(values) > 0 {
		limits := make([]float64, len(bands))
		for i, raw := range bands {
			band, ok := domainNumber(raw)
			if !ok || band <= 0 || band > 100 {
				return nil, errors.New("invalid percentile")
			}
			end := sort.Search(len(values), func(j int) bool {
				return float64(j)/float64(len(values))*100 >= band
			})
			limits[i] = values[end-1]
		}
		return limits, nil
	}
	return values, nil
}
