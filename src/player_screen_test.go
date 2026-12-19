package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestPlayerScreenResponse(t *testing.T) {
	var failure bytes.Buffer
	failure.WriteByte(0)
	message := "Run Scan game first."
	binary.Write(&failure, binary.LittleEndian, uint32(len(message)))
	failure.WriteString(message)
	for _, test := range []struct {
		name string
		data []byte
		want string
	}{
		{"success", []byte{1}, ""},
		{"plugin error", failure.Bytes(), message},
		{"old plugin", nil, "updated DLL"},
		{"invalid status", []byte{2}, "invalid navigation response"},
		{"truncated error", []byte{0, 1}, "could not read"},
		{"oversized error", []byte{0, 1, 16, 0, 0}, "too large"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := decodePlayerScreenResponse(bytes.NewReader(test.data))
			if test.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got %v, want %q", err, test.want)
			}
		})
	}
}
