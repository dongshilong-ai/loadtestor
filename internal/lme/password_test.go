package lme

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"
	"time"
)

func TestEncryptPassword(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})

	now := time.Date(2026, 12, 21, 13, 14, 15, 0, time.UTC)
	encoded, err := EncryptPassword(pemBytes, "secret", now)
	if err != nil {
		t.Fatalf("EncryptPassword: %v", err)
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("base64 decode: %v", err)
	}
	plain, err := rsa.DecryptOAEP(sha1.New(), rand.Reader, key, raw, nil)
	if err != nil {
		t.Fatalf("decrypt: %v", err)
	}
	if got, want := string(plain), "20261221131415secret"; got != want {
		t.Fatalf("plaintext = %q, want %q", got, want)
	}
}

func TestEncryptPasswordRequiresPublicKey(t *testing.T) {
	_, err := EncryptPassword(nil, "secret", time.Now())
	if err == nil || !strings.Contains(err.Error(), "public key") {
		t.Fatalf("EncryptPassword error = %v, want public key error", err)
	}
}

func TestEncryptPasswordRejectsMalformedKey(t *testing.T) {
	_, err := EncryptPassword([]byte("not a pem key"), "secret", time.Now())
	if err == nil {
		t.Fatalf("EncryptPassword(malformed) = nil, want error")
	}
}
