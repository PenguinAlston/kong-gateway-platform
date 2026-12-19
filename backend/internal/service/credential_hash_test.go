package service

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

func TestHashAPIKeyUsesHMACPrefix(t *testing.T) {
	got := HashAPIKey([]byte("server-key"), "plain-secret")
	if !strings.HasPrefix(got, hmacHashPrefix) {
		t.Fatalf("hash = %s", got)
	}
	if !VerifyAPIKey([]byte("server-key"), got, "plain-secret") {
		t.Fatal("hmac verification failed")
	}
	if VerifyAPIKey([]byte("other-key"), got, "plain-secret") {
		t.Fatal("hmac verification accepted the wrong key")
	}
}

func TestVerifyAPIKeyAcceptsLegacySHA256(t *testing.T) {
	sum := sha256.Sum256([]byte("legacy-secret"))
	legacy := hex.EncodeToString(sum[:])
	if !VerifyAPIKey([]byte("server-key"), legacy, "legacy-secret") {
		t.Fatal("legacy hash rejected")
	}
	if VerifyAPIKey([]byte("server-key"), legacy, "other-secret") {
		t.Fatal("legacy hash accepted the wrong secret")
	}
}
