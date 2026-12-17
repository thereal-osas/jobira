package profiles

import "testing"

func TestHideHomeAddress(t *testing.T) {
	latitude, longitude := 53.480759, -2.242631
	original := CleanerProfile{
		Location:     "Flat 2, 10 High Street, M1 1AE",
		City:         "Manchester",
		PostcodeArea: "M1 1AE",
		Latitude:     &latitude,
		Longitude:    &longitude,
	}

	public := hideHomeAddress(original)

	if public.Location != "M1" || public.PostcodeArea != "M1" || public.City != "Manchester" {
		t.Fatalf("got %+v", public)
	}
	if *public.Latitude != 53.48 || *public.Longitude != -2.24 {
		t.Fatalf("got %v, %v", *public.Latitude, *public.Longitude)
	}
	if *original.Latitude != 53.480759 || original.Location == public.Location {
		t.Fatal("the cleaner's own copy changed")
	}
}
