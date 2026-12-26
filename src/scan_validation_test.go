package main

import (
	"strings"
	"testing"
)

func TestScanValidationRejectsDamagedSnapshots(t *testing.T) {
	const valid = `{"complete":true,"meta":{"generated":true},"players":[{"id":1}],"staff":[{"id":2}],"clubs":[{"id":3}]}`
	if err := validateScan([]byte(valid)); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{
		valid[:len(valid)-1],
		strings.Replace(valid, `"complete":true`, `"complete":false`, 1),
		strings.Replace(valid, `"generated":true`, `"generated":null`, 1),
		strings.Replace(valid, `[{"id":1}]`, `[]`, 1),
		strings.Replace(valid, `[{"id":1}]`, `[{"id":}]`, 1),
		strings.Replace(valid, `[{"id":2}]`, `null`, 1),
		valid + ` garbage`,
	} {
		if err := validateScan([]byte(data)); err == nil {
			t.Errorf("accepted damaged snapshot: %s", data)
		}
	}
}
