package geolocation

import (
	"errors"
	"math"
)

const earthRadiusMiles = 3958.7613

var (
	ErrInvalidCoordinates = errors.New("invalid geographic coordinates")
	ErrInvalidRadius      = errors.New("invalid travel radius")
)

type Coordinates struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (c Coordinates) Valid() bool {
	return !math.IsNaN(c.Latitude) &&
		!math.IsNaN(c.Longitude) &&
		!math.IsInf(c.Latitude, 0) &&
		!math.IsInf(c.Longitude, 0) &&
		c.Latitude >= -90 &&
		c.Latitude <= 90 &&
		c.Longitude >= -180 &&
		c.Longitude <= 180
}

func DistanceMiles(from, to Coordinates) (float64, error) {
	if !from.Valid() || !to.Valid() {
		return 0, ErrInvalidCoordinates
	}

	lat1 := from.Latitude * math.Pi / 180
	lat2 := to.Latitude * math.Pi / 180

	deltaLat := (to.Latitude - from.Latitude) * math.Pi / 180
	deltaLon := (to.Longitude - from.Longitude) * math.Pi / 180

	a := math.Pow(math.Sin(deltaLat/2), 2) +
		math.Cos(lat1)*math.Cos(lat2)*
			math.Pow(math.Sin(deltaLon/2), 2)

	a = math.Max(0, math.Min(1, a))

	distance := earthRadiusMiles * 2 * math.Asin(math.Sqrt(a))

	return distance, nil
}

func WithinRadius(from Coordinates, to Coordinates, radiusMiles float64) (bool, error) {
	if math.IsNaN(radiusMiles) || math.IsInf(radiusMiles, 0) ||
		radiusMiles <= 0 {
		return false, ErrInvalidRadius
	}

	distance, err := DistanceMiles(from, to)
	if err != nil {
		return false, err
	}

	return distance <= radiusMiles, nil
}
