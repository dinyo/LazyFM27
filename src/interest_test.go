package main

import (
	"bytes"
	"testing"
)

func TestInterestReply(t *testing.T) {
	ids := []uint32{74059349, 2000484064, 74016169}
	rows, err := decodeInterest(bytes.NewReader([]byte{1, 3, 4, 4, 4, 0, 5}), ids)
	if err != nil || asObject(rows["74059349"])["transfer"] != "Passed 5000" ||
		asObject(rows["2000484064"])["transfer"] != "Passed 10000" ||
		asObject(rows["74016169"])["loan"] != "Already at club" {
		t.Fatal(rows, err)
	}
	for _, bad := range [][]byte{nil, {0}, {2}, {1, 4}, {1, 6, 1}} {
		if _, err := decodeInterest(bytes.NewReader(bad), ids[:1]); err == nil {
			t.Fatalf("invalid response accepted: %v", bad)
		}
	}
}

func TestInterestClub(t *testing.T) {
	s := object{"meta": object{"myClub": "Town"}, "clubs": []any{object{"id": 123, "name": "Town"}}}
	if interestClub(s, "Town") != 123 || interestClub(s, "Other") != 0 {
		t.Fatal("incorrect club")
	}
	s["clubs"] = append(s["clubs"].([]any), object{"id": 456, "name": "Town"})
	if interestClub(s, "Town") != 0 {
		t.Fatal("ambiguous club accepted")
	}
}
