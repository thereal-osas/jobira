package geolocation

import (
	"errors"
	"math"
	"testing"
)

func TestDistanceMiles(t *testing.T) {
	tests := []struct {
		name     string
		from     Coordinates
		to       Coordinates
		expected float64
	}{
		{
			name:     "same location",
			from:     Coordinates{51.5074, -0.1278},
			to:       Coordinates{51.5074, -0.1278},
			expected: 0,
		},
		{
			name:     "London to Paris",
			from:     Coordinates{51.5074, -0.1278},
			to:       Coordinates{48.8566, 2.3522},
			expected: 213,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := DistanceMiles(tt.from, tt.to)
			if err != nil {
				t.Fatal(err)
			}

			if math.Abs(got-tt.expected) > 3 {
				t.Fatalf(
					"expected approximately %.2f miles, got %.2f",
					tt.expected,
					got,
				)
			}
		})
	}
}

func TestWithinRadius(t *testing.T) {
	london := Coordinates{51.5074, -0.1278}
	paris := Coordinates{48.8566, 2.3522}

	tests := []struct {
		name     string
		radius   float64
		expected bool
	}{
		{"within 250 miles", 250, true},
		{"outside 100 miles", 100, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := WithinRadius(london, paris, tt.radius)
			if err != nil {
				t.Fatal(err)
			}

			if got != tt.expected {
				t.Fatalf(
					"expected %v, got %v",
					tt.expected,
					got,
				)
			}
		})
	}
}

func TestInvalidCoordinates(t *testing.T) {
	invalid := Coordinates{
		Latitude:  95,
		Longitude: -0.1278,
	}

	london := Coordinates{51.5074, -0.1278}

	_, err := DistanceMiles(invalid, london)

	if !errors.Is(err, ErrInvalidCoordinates) {
		t.Fatalf("expected ErrInvalidCoordinates, got %v", err)
	}
}

func TestInvalidRadius(t *testing.T) {
	london := Coordinates{51.5074, -0.1278}

	_, err := WithinRadius(london, london, -5)

	if !errors.Is(err, ErrInvalidRadius) {
		t.Fatalf("expected ErrInvalidRadius, got %v", err)
	}
}

func TestExactRadiusBoundary(t *testing.T) {
	london := Coordinates{51.5074, -0.1278}
	paris := Coordinates{48.8566, 2.3522}

	distance, err := DistanceMiles(london, paris)
	if err != nil {
		t.Fatal(err)
	}

	inside, err := WithinRadius(london, paris, distance)
	if err != nil {
		t.Fatal(err)
	}

	if !inside {
		t.Fatal("expected location exactly on radius boundary to match")
	}
}
