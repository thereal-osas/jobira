package geolocation

import "testing"

func TestPublicArea(t *testing.T) {
	for input, want := range map[string]string{
		"Flat 2, 10 High Street, M1 1AE": "M1",
		"10 High Street, sw1a 1aa":       "SW1A",
		"M1":                             "M1",
		"Manchester":                     "Manchester",
		"10 High Street, Leeds":          "Leeds",
		"10 High Street":                 "High Street",
		"12b":                            "",
		"":                               "",
	} {
		if got := PublicArea(input); got != want {
			t.Errorf("PublicArea(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestPublicCoordinate(t *testing.T) {
	exact := 53.480759
	if got := PublicCoordinate(&exact); got == nil || *got != 53.48 || exact != 53.480759 {
		t.Fatalf("got %v", got)
	}
	if PublicCoordinate(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestPublicPlace(t *testing.T) {
	for input, want := range map[string]string{
		"Leeds, UK":             "Leeds, UK",
		"10 High Street, Leeds": "Leeds",
		"M1 1AE":                "M1",
		"M1":                    "M1",
	} {
		if got := PublicPlace(input); got != want {
			t.Errorf("PublicPlace(%q) = %q, want %q", input, got, want)
		}
	}
}
