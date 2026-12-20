package main

import (
	"bytes"
	"slices"
	"testing"
)

func TestDecodeGameTactic(t *testing.T) {
	raw := []byte{1, 11, 1, 2, 3, 5, 6, 8, 10, 17, 19, 21, 23}
	ids, err := decodeGameTactic(bytes.NewReader(raw))
	if err != nil || !slices.Equal(ids, []int{1, 2, 3, 5, 6, 8, 10, 17, 19, 21, 23}) {
		t.Fatalf("positions %v: %v", ids, err)
	}
	for _, bad := range [][]byte{raw[:12], {1, 10}, {0, 2, 0, 0, 0, 'n', 'o'}} {
		if _, err := decodeGameTactic(bytes.NewReader(bad)); err == nil {
			t.Fatalf("accepted %v", bad)
		}
	}
	for _, id := range []byte{0, 2, 24, 25} {
		raw[2] = id
		if _, err := decodeGameTactic(bytes.NewReader(raw)); err == nil {
			t.Fatalf("accepted %v", raw)
		}
	}
}
