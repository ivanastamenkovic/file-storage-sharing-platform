package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writePEM(t *testing.T, name, blockType string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	content := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: data})
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func testCertificate(t *testing.T, notBefore, notAfter time.Time) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: notBefore, NotAfter: notAfter}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyData, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return writePEM(t, "cert.pem", "CERTIFICATE", cert), writePEM(t, "key.pem", "PRIVATE KEY", keyData)
}

func TestLoadCertificate(t *testing.T) {
	now := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	cert, key := testCertificate(t, now.Add(-day), now.Add(day))
	_, otherKey := testCertificate(t, now.Add(-day), now.Add(day))
	expiredCert, expiredKey := testCertificate(t, now.Add(-2*day), now.Add(-day))

	tests := []struct {
		name     string
		certFile string
		keyFile  string
		wantErr  bool
	}{
		{"valid certificate", cert, key, false},
		{"paths are not set", "", "", true},
		{"file does not exist", "missing.pem", key, true},
		{"key of another certificate", cert, otherKey, true},
		{"expired certificate", expiredCert, expiredKey, true},
	}
	for _, tt := range tests {
		if _, err := loadCertificate(tt.certFile, tt.keyFile, now); (err != nil) != tt.wantErr {
			t.Errorf("%s: got error %v, want error: %t", tt.name, err, tt.wantErr)
		}
	}
}
