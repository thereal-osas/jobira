package jobs

import (
	"bytes"
	"encoding/json"
)

type OptionalPropertyID struct {
	Present bool
	Value   *uint
}

func (o *OptionalPropertyID) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		o.Present = true
		o.Value = nil
		return nil
	}

	var value uint

	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}

	o.Present = true
	o.Value = &value

	return nil
}
