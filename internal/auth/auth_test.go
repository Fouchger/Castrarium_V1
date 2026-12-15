package auth

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestHashPassword_UsesRequiredCost(t *testing.T) {
	hash, err := HashPassword("correct horse battery staple")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}

	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		t.Fatalf("bcrypt.Cost() returned error: %v", err)
	}
	if cost < BcryptCost {
		t.Errorf("hash cost = %d, want >= %d", cost, BcryptCost)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("correct horse battery staple")); err != nil {
		t.Errorf("CompareHashAndPassword() failed on the password just hashed: %v", err)
	}
}

func TestHashPassword_DifferentHashesEachTime(t *testing.T) {
	a, err := HashPassword("same password")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	b, err := HashPassword("same password")
	if err != nil {
		t.Fatalf("HashPassword() returned error: %v", err)
	}
	if a == b {
		t.Error("HashPassword() produced identical hashes for the same input twice -- salt isn't varying")
	}
	if strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		t.Error("HashPassword() produced an empty hash")
	}
}
