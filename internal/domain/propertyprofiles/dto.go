package propertyprofiles

import "strings"

type CreatePropertyRequest struct {
	CompanyID            *uint   `json:"company_id,omitempty"`
	Name                 string  `json:"name"`
	PropertyType         string  `json:"property_type"`
	PropertyPurpose      string  `json:"property_purpose,omitempty"`
	AddressLine1         string  `json:"address_line_1"`
	AddressLine2         *string `json:"address_line_2,omitempty"`
	City                 string  `json:"city"`
	Postcode             string  `json:"postcode"`
	Bedrooms             *int    `json:"bedrooms,omitempty"`
	Bathrooms            *int    `json:"bathrooms,omitempty"`
	AccessInstructions   *string `json:"access_instructions,omitempty"`
	CleaningInstructions *string `json:"cleaning_instructions,omitempty"`
}

type UpdatePropertyRequest = CreatePropertyRequest

func (r *CreatePropertyRequest) Normalize() {
	r.Name = strings.TrimSpace(r.Name)
	r.PropertyType = strings.ToLower(strings.TrimSpace(r.PropertyType))
	r.PropertyPurpose = strings.ToLower(strings.TrimSpace(r.PropertyPurpose))
	r.AddressLine1 = strings.TrimSpace(r.AddressLine1)
	r.City = strings.TrimSpace(r.City)
	r.Postcode = strings.ToUpper(strings.TrimSpace(r.Postcode))

	normalizeOptionalString(r.AddressLine2)
	normalizeOptionalString(r.AccessInstructions)
	normalizeOptionalString(r.CleaningInstructions)
}

func normalizeOptionalString(value *string) {
	if value != nil {
		*value = strings.TrimSpace(*value)
	}
}

func (r CreatePropertyRequest) Validate() bool {
	if r.PropertyPurpose != "" &&
		!ValidPropertyPurpose(r.PropertyPurpose, r.PropertyType) {
		return false
	}

	if r.CompanyID != nil && *r.CompanyID == 0 {
		return false
	}

	if r.Name == "" ||
		len(r.Name) > 150 ||
		!ValidPropertyType(r.PropertyType) ||
		r.AddressLine1 == "" ||
		r.City == "" ||
		len(r.City) > 120 ||
		r.Postcode == "" ||
		len(r.Postcode) > 20 {
		return false
	}

	if r.Bedrooms != nil && (*r.Bedrooms < 0 || *r.Bedrooms > 100) {
		return false
	}

	if r.Bathrooms != nil && (*r.Bathrooms < 0 || *r.Bathrooms > 100) {
		return false
	}

	return true
}
