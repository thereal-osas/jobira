package geolocation

import "testing"

func TestExtractUKPostcode(t *testing.T) {
	tests := []struct {
		input    string
		expected string
		ok       bool
	}{
		{input: "M1 1AE", expected: "M1 1AE", ok: true},
		{input: "m11ae", expected: "M1 1AE", ok: true},
		{input: "  sw1a   1aa ", expected: "SW1A 1AA", ok: true},
		{input: "EC1A 1BB", expected: "EC1A 1BB", ok: true},
		{input: "10 High Street, Manchester M1 1AE", expected: "M1 1AE", ok: true},
		{input: "M1", expected: "M1", ok: true},
		{input: "sw1a", expected: "SW1A", ok: true},
		{input: "Manchester city centre", ok: false},
		{input: "London", ok: false},
		{input: "Room M1, Manchester", ok: false},
		{input: "", ok: false},
	}

	for _, tc := range tests {
		got, ok := ExtractUKPostcode(tc.input)

		if ok != tc.ok || got != tc.expected {
			t.Fatalf(
				"ExtractUKPostcode(%q) = %q, %v; expected %q, %v",
				tc.input,
				got,
				ok,
				tc.expected,
				tc.ok,
			)
		}
	}
}
