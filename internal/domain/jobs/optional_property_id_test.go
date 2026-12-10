package jobs

import (
	"encoding/json"
	"testing"
)

func TestOptionalPropertyID(t *testing.T) {
	propertyID := uint(10)
	zeroID := uint(0)

	tests := []struct {
		name        string
		body        string
		wantPresent bool
		wantValue   *uint
		wantError   bool
	}{
		{
			name: "omitted property",
			body: `{"title":"Cleaner needed"}`,
		},
		{
			name:        "explicit null",
			body:        `{"property_id":null}`,
			wantPresent: true,
		},
		{
			name:        "valid property ID",
			body:        `{"property_id":10}`,
			wantPresent: true,
			wantValue:   &propertyID,
		},
		{
			name:        "zero property ID",
			body:        `{"property_id":0}`,
			wantPresent: true,
			wantValue:   &zeroID,
		},
		{
			name:      "negative property ID",
			body:      `{"property_id":-1}`,
			wantError: true,
		},
		{
			name:      "string property ID",
			body:      `{"property_id":"10"}`,
			wantError: true,
		},
		{
			name:      "decimal property ID",
			body:      `{"property_id":10.5}`,
			wantError: true,
		},
		{
			name:      "boolean property ID",
			body:      `{"property_id":true}`,
			wantError: true,
		},
		{
			name:      "object property ID",
			body:      `{"property_id":{"id":10}}`,
			wantError: true,
		},
		{
			name:      "array property ID",
			body:      `{"property_id":[10]}`,
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var req UpdateJobRequest

			err := json.Unmarshal([]byte(tt.body), &req)

			if tt.wantError {
				if err == nil {
					t.Fatal("expected JSON decoding error")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected decoding error: %v", err)
			}

			if req.PropertyID.Present != tt.wantPresent {
				t.Fatalf(
					"expected present=%v, got %v",
					tt.wantPresent,
					req.PropertyID.Present,
				)
			}

			if !sameOptionalUint(
				req.PropertyID.Value,
				tt.wantValue,
			) {
				t.Fatalf(
					"unexpected property value: %v",
					req.PropertyID.Value,
				)
			}
		})
	}
}
