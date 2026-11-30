package kycstorage

import (
	"bytes"
	"errors"
)

var ErrInvalidFileSignature = errors.New("invalid KYC file signature")

func ValidateFileSignature(contentType string, header []byte) error {
	normalizedType, err := AllowedDocumentExtension(contentType)
	if err != nil {
		return err
	}

	switch normalizedType {
	case ".pdf":
		if len(header) < 5 ||
			!bytes.Equal(header[:5], []byte("%PDF-")) {
			return ErrInvalidFileSignature
		}

	case ".jpg":
		if len(header) < 3 ||
			!bytes.Equal(header[:3], []byte{0xFF, 0xD8, 0xFF}) {
			return ErrInvalidFileSignature
		}

	case ".png":
		signature := []byte{
			0x89, 0x50, 0x4E, 0x47,
			0x0D, 0x0A, 0x1A, 0x0A,
		}

		if len(header) < len(signature) ||
			!bytes.Equal(header[:len(signature)], signature) {
			return ErrInvalidFileSignature
		}
	}

	return nil
}
