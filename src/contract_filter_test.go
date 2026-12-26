package main

import (
	"reflect"
	"testing"
)

func TestContractExpiryFilters(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{"id": 1, "name": "A", "_domain": object{"monthsUntil": -1.0}},
			object{"id": 2, "name": "B", "_domain": object{"monthsUntil": 0.5}},
			object{"id": 3, "name": "C", "_domain": object{"monthsUntil": 2.0}},
			object{"id": 4, "name": "D", "_domain": object{"monthsUntil": 5.0}},
			object{"id": 5, "name": "E", "_domain": object{"monthsUntil": 10.0}},
			object{"id": 6, "name": "F", "_domain": object{}},
		},
	}}
	for _, tc := range []struct {
		expiry string
		want   []any
	}{
		{"expired", []any{1}},
		{"exp1", []any{2}},
		{"exp3", []any{2, 3}},
		{"exp6", []any{2, 3, 4}},
		{"exp12", []any{2, 3, 4, 5}},
	} {
		t.Run(tc.expiry, func(t *testing.T) {
			ids, err := app.ApplyDomainFilters(object{
				"mode": "players", "sortKey": "name", "sortDir": 1,
				"filters": object{"contractExpiry": tc.expiry},
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("IDs = %v, want %v", ids, tc.want)
			}
		})
	}
}

func TestContractTypeFilters(t *testing.T) {
	app := &App{domainSnapshot: object{
		"players": []any{
			object{"id": 1, "name": "A", "contractType": "amateur", "_domain": object{"monthsUntil": -1.0}},
			object{"id": 2, "name": "B", "contractType": "amateur", "_domain": object{"monthsUntil": 2.0}},
			object{"id": 3, "name": "C", "contractType": "non-contract", "_domain": object{}},
			object{"id": 4, "name": "D", "contractType": "youth", "_domain": object{}},
			object{"id": 5, "name": "E", "wage": 0, "_domain": object{}},
		},
	}}
	for _, tc := range []struct {
		name    string
		filters object
		want    []any
	}{
		{"all", object{}, []any{1, 2, 3, 4, 5}},
		{"obsolete full-part-time values are ignored", object{"contractTypes": []any{"full-time", "part-time"}}, []any{1, 2, 3, 4, 5}},
		{"mixed preset", object{"contractTypes": []any{"amateur", "non-contract", "youth"}}, []any{3}},
		{"removed", object{"contractTypes": []any{"amateur", "month-to-month", "youth"}}, []any{1, 2, 3, 4, 5}},
		{"expired", object{"contractTypes": []any{"expired"}}, []any{1}},
		{"either", object{"contractTypes": []any{"expired", "non-contract"}}, []any{1, 3}},
		{"non-contract", object{"contractTypes": []any{"non-contract"}}, []any{3}},
		{"expiry", object{"contractTypes": []any{"non-contract"}, "contractExpiry": "exp3"}, []any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ids, err := app.ApplyDomainFilters(object{
				"mode": "players", "sortKey": "name", "sortDir": 1, "filters": tc.filters,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(ids, tc.want) {
				t.Fatalf("IDs = %v, want %v", ids, tc.want)
			}
		})
	}
}
