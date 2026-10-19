package geolocation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const postcodesIOBaseURL = `https://api.postcodes.io`

type PostcodesIOResolver struct {
	client  *http.Client
	baseURL string
}

func NewPostcodesIOResolver(client *http.Client) *PostcodesIOResolver {
	if client == nil {
		client = &http.Client{
			Timeout: 5 * time.Second,
		}
	}

	return &PostcodesIOResolver{
		client:  client,
		baseURL: postcodesIOBaseURL,
	}
}

type postcodesIOResponse struct {
	Status int `json:"status"`
	Result *struct {
		Postcode      string          `json:"postcode"`
		Outcode       string          `json:"outcode"`
		Latitude      *float64        `json:"latitude"`
		Longitude     *float64        `json:"longitude"`
		AdminDistrict json.RawMessage `json:"admin_district"`
	} `json:"result"`
}

func (r *PostcodesIOResolver) Resolve(ctx context.Context, countryCode string, postalCode string) (*Location, error) {
	countryCode = NormalizeCountryCode(countryCode)
	postalCode = NormalizePostalCode(postalCode)

	if err := ValidateLocationInput(countryCode, postalCode); err != nil {
		return nil, err
	}

	if countryCode != "GB" {
		return nil, ErrUnsupportedCountry
	}

	endpointType := "postcodes"

	if !strings.Contains(postalCode, " ") {
		compact := strings.ReplaceAll(postalCode, " ", "")

		// A full UK postcode has an inward code of three characters.
		// Outward codes contain only the district portion.
		if len(compact) <= 4 {
			endpointType = "outcodes"
		}
	}

	endpoint := strings.TrimRight(r.baseURL, "/") +
		"/" + endpointType + "/" + url.PathEscape(postalCode)

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		endpoint,
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create postcode request: %w", err)
	}

	resp, err := r.client.Do(req)

	if err != nil {
		return nil, fmt.Errorf("postcode lookup failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, ErrLocationNotFound
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"postcode service returned HTTP %d",
			resp.StatusCode,
		)
	}

	var data postcodesIOResponse

	if err := json.NewDecoder(
		io.LimitReader(resp.Body, 1<<20),
	).Decode(&data); err != nil {
		return nil, fmt.Errorf("decode postcode response: %w", err)
	}

	if data.Status != http.StatusOK || data.Result == nil {
		return nil, ErrLocationNotFound
	}

	result := data.Result

	if result.Latitude == nil || result.Longitude == nil {
		return nil, ErrLocationNotFound
	}

	coords := Coordinates{
		Latitude:  *result.Latitude,
		Longitude: *result.Longitude,
	}

	if !coords.Valid() {
		return nil, errors.Join(
			ErrLocationNotFound,
			ErrInvalidCoordinates,
		)
	}

	var city string

	if len(result.AdminDistrict) > 0 &&
		string(result.AdminDistrict) != "null" {

		if result.AdminDistrict[0] == '"' {
			if err := json.Unmarshal(result.AdminDistrict, &city); err != nil {
				return nil, fmt.Errorf("decode admin district: %w", err)
			}
		} else {
			var districts []string

			if err := json.Unmarshal(result.AdminDistrict, &districts); err != nil {
				return nil, fmt.Errorf("decode admin districts: %w", err)
			}

			if len(districts) > 0 {
				city = districts[0]
			}
		}
	}

	resolvedPostcode := result.Postcode

	if endpointType == "outcodes" {
		resolvedPostcode = result.Outcode
	}

	if resolvedPostcode == "" {
		return nil, ErrLocationNotFound
	}

	return &Location{
		CountryCode: "GB",
		PostalCode:  NormalizePostalCode(resolvedPostcode),
		City:        city,
		Coordinates: coords,
	}, nil

}

var _ Resolver = (*PostcodesIOResolver)(nil)
