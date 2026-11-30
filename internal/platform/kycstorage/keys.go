package kycstorage

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var ErrInvalidObjectKey = errors.New("invalid KYC object key")

var documentNamePattern = regexp.MustCompile(
	`^[a-f0-9]{32}\.(pdf|jpg|jpeg|png)$`,
)

func ValidateObjectKey(ownerType string, ownerID uint, objectKey string) error {
	if ownerID == 0 {
		return ErrInvalidObjectKey
	}

	if ownerType != "users" && ownerType != "companies" {
		return ErrInvalidObjectKey
	}

	prefix := fmt.Sprintf("kyc/%s/%d/", ownerType, ownerID)

	if !strings.HasPrefix(objectKey, prefix) {
		return ErrInvalidObjectKey
	}

	filename := strings.TrimPrefix(objectKey, prefix)

	if !documentNamePattern.MatchString(filename) {
		return ErrInvalidObjectKey
	}

	return nil
}
