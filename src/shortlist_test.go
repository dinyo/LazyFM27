package main

import (
	"bytes"
	"slices"
	"testing"
)

func TestGameShortlistResponse(t *testing.T) {
	data := []byte{1, 2, 0, 0, 0, 7, 0, 0, 0, 8, 0, 0, 0, 2, 0, 0, 0, '2', '7'}
	got, err := decodeGameShortlist(bytes.NewReader(data))
	if err != nil || got["gameVersion"] != "27" || !slices.Equal(got["ids"].([]uint32), []uint32{7, 8}) {
		t.Fatalf("response: %v, %v", got, err)
	}
	for i := range data {
		if _, err := decodeGameShortlist(bytes.NewReader(data[:i])); err == nil {
			t.Fatalf("accepted truncated response at %d", i)
		}
	}
	data[5] = 0
	for _, bad := range [][]byte{data, {1, 255, 255, 255, 255}, {0, 1, 0, 0, 0, 'x'}, {2}} {
		if _, err := decodeGameShortlist(bytes.NewReader(bad)); err == nil {
			t.Fatal("accepted invalid shortlist")
		}
	}
}
