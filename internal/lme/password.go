package lme

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"fmt"
	"time"
)

// passwordTimeFormat is the UTC timestamp prefixed to the password before
// encryption, as required by the Logon password scheme.
const passwordTimeFormat = "20060102150405"

// EncryptPassword prepares the Logon Password field: it prefixes the current
// UTC time (YYYYMMDDHHMMSS) to the password, encrypts it with RSA-OAEP
// (SHA-1/MGF1) using the supplied 2048-bit public key, and base64 encodes the
// result.
func EncryptPassword(publicKeyPEM []byte, password string, now time.Time) (string, error) {
	if len(publicKeyPEM) == 0 {
		return "", fmt.Errorf("lme: RSA public key is required to encrypt the password")
	}
	pub, err := ParsePublicKey(publicKeyPEM)
	if err != nil {
		return "", err
	}
	if pub.N.BitLen() != 2048 {
		return "", fmt.Errorf("lme: RSA public key must be 2048 bits, got %d", pub.N.BitLen())
	}
	plaintext := now.UTC().Format(passwordTimeFormat) + password
	ciphertext, err := rsa.EncryptOAEP(sha1.New(), rand.Reader, pub, []byte(plaintext), nil)
	if err != nil {
		return "", fmt.Errorf("lme: encrypt password: %w", err)
	}
	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

// ParsePublicKey accepts a PEM-encoded PKIX public key, PKCS#1 public key, or
// RSA private key and returns the RSA public key.
func ParsePublicKey(data []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("lme: public key is not PEM encoded")
	}
	if key, err := x509.ParsePKIXPublicKey(block.Bytes); err == nil {
		pub, ok := key.(*rsa.PublicKey)
		if !ok {
			return nil, fmt.Errorf("lme: public key is %T, want RSA", key)
		}
		return pub, nil
	}
	if key, err := x509.ParsePKCS1PublicKey(block.Bytes); err == nil {
		return key, nil
	}
	if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return &key.PublicKey, nil
	}
	if key, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if priv, ok := key.(*rsa.PrivateKey); ok {
			return &priv.PublicKey, nil
		}
	}
	return nil, fmt.Errorf("lme: unsupported public key format")
}
