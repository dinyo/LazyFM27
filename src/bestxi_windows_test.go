package main

import "testing"

func TestManagedClubWithoutSnapshotID(t *testing.T) {
	meta := object{"myClub": "Manchester City"}
	snapshot := object{"meta": meta, "clubs": []any{
		object{"id": 2000104573, "name": "Manchester City"},
		object{"id": 679, "name": "Manchester City"},
		object{"id": 123, "name": "Another club"},
	}}
	if !matchesManagedClub(snapshot, 679) || matchesManagedClub(snapshot, 123) || matchesManagedClub(snapshot, 999) {
		t.Fatal("must match the live UID and scanned name")
	}
	meta["myClubId"] = 2000104573
	if matchesManagedClub(snapshot, 679) {
		t.Fatal("explicit mismatched club ID must be rejected")
	}
}

func TestValidateXI(t *testing.T) {
	var players []XIPick
	for i, position := range []int{23, 21, 17, 15, 13, 9, 6, 5, 3, 2, 1} {
		players = append(players, XIPick{uint32(i + 1), position})
	}
	if err := validateXI(players); err != nil {
		t.Fatal(err)
	}
	if validateXI(players[:10]) == nil {
		t.Fatal("accepted incomplete lineup")
	}
	for _, invalid := range []XIPick{{0, 1}, {1, 1}, {11, 2}, {11, 25}, {11, 4}} {
		players[10] = invalid
		if validateXI(players) == nil {
			t.Fatalf("accepted invalid goalkeeper slot: %+v", invalid)
		}
	}
}
