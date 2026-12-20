package main

import (
	"bytes"
	"testing"
)

func TestAvailability(t *testing.T) {
	ids := []uint32{10, 20, 30, 40}
	result, err := decodeAvailability(bytes.NewReader([]byte{1, 25, 26, 24, 36}), ids)
	if err != nil {
		t.Fatal(err)
	}
	blocked := result["blocked"].(map[uint32]string)
	if blocked[10] != "Injured" || blocked[20] != "Suspended" || blocked[30] != "" ||
		blocked[40] != "Unavailable in FM" || len(result["checked"].([]uint32)) != 3 {
		t.Fatal(result)
	}
	for _, raw := range [][]byte{{1}, {1, 1, 2, 3, 4}, {0, 2, 0, 0, 0, 'n', 'o'}} {
		if _, err := decodeAvailability(bytes.NewReader(raw), ids); err == nil {
			t.Fatal("accepted invalid response")
		}
	}
}
