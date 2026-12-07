package auth

import (
	"strings"
	"testing"
)

func TestHashAndCheck(t *testing.T) {
	h, err := HashPassword("rahasia-123")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, "rahasia-123") {
		t.Fatal("password benar harus lolos")
	}
	if CheckPassword(h, "rahasia-124") {
		t.Fatal("password salah tidak boleh lolos")
	}
}

// Hash buatan Laravel memakai awalan $2y$ (algoritma sama dengan $2a$/$2b$). Akun lama harus tetap bisa login.
func TestAcceptsLaravelStyleHash(t *testing.T) {
	h, err := HashPassword("kata-sandi-lama")
	if err != nil {
		t.Fatal(err)
	}
	laravel := "$2y$" + strings.TrimPrefix(h, h[:4])
	if !strings.HasPrefix(laravel, "$2y$12$") {
		t.Fatalf("hash uji tidak berbentuk Laravel: %s", laravel)
	}
	if !CheckPassword(laravel, "kata-sandi-lama") {
		t.Fatal("hash $2y$ harus diterima")
	}
}

func TestLongPasswordIsClippedConsistently(t *testing.T) {
	long := strings.Repeat("a", 100)
	h, err := HashPassword(long)
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, long) {
		t.Fatal("password panjang harus bisa diverifikasi")
	}
}

func TestTokens(t *testing.T) {
	p1, h1, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	p2, _, _ := NewToken()
	if p1 == p2 {
		t.Fatal("token harus unik")
	}
	if len(p1) != 64 || len(h1) != 64 {
		t.Fatalf("panjang token/hash tak terduga: %d %d", len(p1), len(h1))
	}
	if HashToken(p1) != h1 {
		t.Fatal("HashToken harus deterministik")
	}
	if p1 == h1 {
		t.Fatal("hash tidak boleh sama dengan token asli")
	}
}
