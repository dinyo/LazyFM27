package main

import (
	"slices"
	"testing"
)

func TestFMFRoundTrip(t *testing.T) {
	data, err := packFMF("Test: shortlist", []uint32{99, 4, 4, 0})
	if err != nil {
		t.Fatal(err)
	}
	result, err := unpackFMF(data)
	if err != nil {
		t.Fatal(err)
	}
	if result["name"] != "Test_ shortlist" || !slices.Equal(result["ids"].([]uint32), []uint32{4, 99}) {
		t.Fatalf("unexpected shortlist: %v", result)
	}
	if _, err := unpackFMF(data[:len(data)-5]); err == nil {
		t.Fatal("accepted truncated FMF")
	}
}
