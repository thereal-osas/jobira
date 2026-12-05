package propertyprofiles

import "time"

const (
	PropertyTypeFlat       = "flat"
	PropertyTypeHouse      = "house"
	PropertyTypeAirbnb     = "airbnb"
	PropertyTypeOffice     = "office"
	PropertyTypeCommercial = "commercial"
	PropertyTypeOther      = "other"
)

type Property struct {
	ID                   uint      `json:"id"`
	OwnerUserID          uint      `json:"owner_user_id"`
	CompanyID            *uint     `json:"company_id,omitempty"`
	Name                 string    `json:"name"`
	PropertyType         string    `json:"property_type"`
	PropertyPurpose      string    `json:"property_purpose,omitempty"`
	AddressLine1         string    `json:"address_line_1"`
	AddressLine2         *string   `json:"address_line_2,omitempty"`
	City                 string    `json:"city"`
	Postcode             string    `json:"postcode"`
	Bedrooms             *int      `json:"bedrooms,omitempty"`
	Bathrooms            *int      `json:"bathrooms,omitempty"`
	AccessInstructions   *string   `json:"access_instructions,omitempty"`
	CleaningInstructions *string   `json:"cleaning_instructions,omitempty"`
	IsActive             bool      `json:"is_active"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

func ValidPropertyType(propertyType string) bool {
	switch propertyType {
	case PropertyTypeFlat,
		PropertyTypeHouse,
		PropertyTypeAirbnb,
		PropertyTypeOffice,
		PropertyTypeCommercial,
		PropertyTypeOther:
		return true
	default:
		return false
	}
}
