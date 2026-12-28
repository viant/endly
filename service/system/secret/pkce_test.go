package secret

import (
	"crypto/sha256"
	"encoding/base64"
	"testing"
)

func TestPKCE(t *testing.T) {
	first, second := newPKCE(), newPKCE()
	if len(first.Verifier) < 43 || len(first.Verifier) > 128 || first.Verifier == second.Verifier {
		t.Fatal("expected fresh PKCE verifiers of the required length")
	}
	sum := sha256.Sum256([]byte(first.Verifier))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != first.Challenge {
		t.Fatal("expected an unpadded S256 challenge")
	}
}
