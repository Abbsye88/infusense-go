// Package auth: hash password (bcrypt, kompatibel dengan hash Laravel "$2y$") dan token API.
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"

	"golang.org/x/crypto/bcrypt"
)

// 12 = bawaan Laravel (BCRYPT_ROUNDS), jadi akun lama dan baru sama kuatnya.
const bcryptCost = 12

// bcrypt hanya membaca 72 byte pertama. Dipotong eksplisit supaya perilakunya sama di semua versi
// pustaka dan sama dengan Laravel.
const maxPasswordBytes = 72

func clip(p string) []byte {
	b := []byte(p)
	if len(b) > maxPasswordBytes {
		b = b[:maxPasswordBytes]
	}
	return b
}

func HashPassword(plain string) (string, error) {
	h, err := bcrypt.GenerateFromPassword(clip(plain), bcryptCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// CheckPassword juga menerima hash buatan Laravel ($2y$...) sehingga akun lama tetap bisa login.
func CheckPassword(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), clip(plain)) == nil
}

// NewToken membuat token acak 256-bit. plain dikirim ke browser; hash disimpan di database.
func NewToken() (plain, hash string, err error) {
	b := make([]byte, 32)
	if _, err = rand.Read(b); err != nil {
		return "", "", err
	}
	plain = hex.EncodeToString(b)
	return plain, HashToken(plain), nil
}

func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
