package kycstorage

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
)

func GenerateObjectKey(ownerType string, ownerID uint, extension string) (string, error) {
	extension = strings.ToLower(strings.TrimSpace(extension))

	switch extension {
	case ".pdf", ".jpg", ".jpeg", ".png":
	default:
		return "", ErrInvalidObjectKey
	}

	if ownerID == 0 || (ownerType != "users" && ownerType != "companies") {
		return "", ErrInvalidObjectKey
	}

	randomBytes := make([]byte, 16)

	if _, err := rand.Read(randomBytes); err != nil {
		return "", fmt.Errorf("generate KYC document key: %w", err)
	}

	objectKey := fmt.Sprintf(
		"kyc/%s/%d/%s%s",
		ownerType,
		ownerID,
		hex.EncodeToString(randomBytes),
		extension,
	)

	if err := ValidateObjectKey(ownerType, ownerID, objectKey); err != nil {
		return "", err
	}

	return objectKey, nil
}
