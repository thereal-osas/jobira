package password

import (
	"sync"

	"golang.org/x/crypto/bcrypt"
)

func Hash(raw string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hashed), nil
}

var dummyHash = sync.OnceValue(func() []byte {
	hashed, _ := bcrypt.GenerateFromPassword([]byte("no account uses this"), bcrypt.DefaultCost)
	return hashed
})

// CompareDummy does the work of Compare for an account that doesn't exist.
func CompareDummy(plainPassword string) {
	_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(plainPassword))
}

func Compare(hashedPassword, plainPassword string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(plainPassword))
}
