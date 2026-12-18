package auth

import "testing"

func TestAccessTokenRoundTrip(t *testing.T) {
	secret := "test-jwt-secret-key-at-least-32-chars"
	token, err := CreateAccessToken("user123", "host@example.com", "Demo Host", secret)
	if err != nil {
		t.Fatalf("CreateAccessToken failed: %v", err)
	}

	claims, err := VerifyAccessToken(token, secret)
	if err != nil {
		t.Fatalf("VerifyAccessToken failed: %v", err)
	}
	if claims.UserID != "user123" || claims.Email != "host@example.com" || claims.Name != "Demo Host" {
		t.Fatalf("unexpected claims: %+v", claims)
	}

	if _, err := VerifyAccessToken(token, "wrong-secret-key-at-least-32-chars"); err == nil {
		t.Fatal("expected verification failure with wrong secret")
	}
}

func TestVoterTokenRoundTripAndTamperRejection(t *testing.T) {
	secret := "test-voter-secret-key-at-least-32-chars"
	tok := IssueVoterToken(secret)

	id, ok := VerifyVoterToken(tok, secret)
	if !ok || id == "" {
		t.Fatalf("expected valid voter token, got id=%q ok=%v", id, ok)
	}

	// Tampered signature must fail constant-time HMAC check.
	if _, ok := VerifyVoterToken(id+".deadbeef", secret); ok {
		t.Fatal("expected tampered voter token to fail")
	}
	if _, ok := VerifyVoterToken("forged", secret); ok {
		t.Fatal("expected malformed voter token to fail")
	}

	if HashVoterID(id) == id || len(HashVoterID(id)) != 64 {
		t.Fatal("expected 64-char sha256 digest")
	}
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("SecretPass123!")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	if !VerifyPassword("SecretPass123!", hash) {
		t.Fatal("expected valid password to verify")
	}
	if VerifyPassword("WrongPass!", hash) {
		t.Fatal("expected wrong password to fail verification")
	}
}
