package main

import (
	"errors"
	"sort"
)

// DomainRankValues returns the complete ranked population for one metric.
// Frontend code only maps a rank percentile to its display color.
func (a *App) DomainRankValues(request object) ([]float64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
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
	return values, nil
}
