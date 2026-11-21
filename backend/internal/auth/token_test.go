package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestIssueAndParseToken(t *testing.T) {
	manager := NewTokenManager("0123456789abcdef0123456789abcdef", "cloudforge-test", time.Hour)
	userID := uuid.New()

	token, expires, err := manager.Issue(userID, []string{"student", "admin"})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if token == "" {
		t.Fatal("empty token")
	}
	if time.Until(expires) < 55*time.Minute {
		t.Fatalf("unexpected expiry: %v", expires)
	}

	claims, err := manager.Parse(token)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if claims.Subject != userID.String() {
		t.Fatalf("subject = %q, want %q", claims.Subject, userID)
	}
	if len(claims.Roles) != 2 || claims.Roles[0] != "student" {
		t.Fatalf("roles = %v", claims.Roles)
	}
	if claims.Issuer != "cloudforge-test" {
		t.Fatalf("issuer = %q", claims.Issuer)
	}
}

func TestParseRejectsWrongSecretAndIssuer(t *testing.T) {
	manager := NewTokenManager("0123456789abcdef0123456789abcdef", "cloudforge-test", time.Hour)
	token, _, err := manager.Issue(uuid.New(), []string{"student"})
	if err != nil {
		t.Fatal(err)
	}

	otherSecret := NewTokenManager("ffffffffffffffffffffffffffffffff", "cloudforge-test", time.Hour)
	if _, err := otherSecret.Parse(token); err == nil {
		t.Fatal("token accepted with a different secret")
	}

	otherIssuer := NewTokenManager("0123456789abcdef0123456789abcdef", "someone-else", time.Hour)
	if _, err := otherIssuer.Parse(token); err == nil {
		t.Fatal("token accepted with a different issuer")
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	manager := NewTokenManager("0123456789abcdef0123456789abcdef", "cloudforge-test", -time.Minute)
	token, _, err := manager.Issue(uuid.New(), []string{"student"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Parse(token); err == nil {
		t.Fatal("expired token accepted")
	}
}
