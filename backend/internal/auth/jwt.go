package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// CreatorClaims defines the JWT claims for authenticated poll creators.
type CreatorClaims struct {
	UserID string `json:"uid"`
	Email  string `json:"email"`
	Name   string `json:"name"`
	jwt.RegisteredClaims
}

// CreateAccessToken mints a signed HS256 JWT valid for 7 days.
func CreateAccessToken(userID, email, name, secret string) (string, error) {
	now := time.Now().UTC()
	claims := CreatorClaims{
		UserID: userID,
		Email:  email,
		Name:   name,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(7 * 24 * time.Hour)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// VerifyAccessToken parses and validates a creator JWT.
func VerifyAccessToken(tokenStr, secret string) (*CreatorClaims, error) {
	parsed, err := jwt.ParseWithClaims(tokenStr, &CreatorClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, err
	}

	claims, ok := parsed.Claims.(*CreatorClaims)
	if !ok || !parsed.Valid || claims.UserID == "" {
		return nil, errors.New("invalid token claims")
	}
	return claims, nil
}

// IssueVoterToken creates a signed voter identifier (<uuid>.<hmac>) so clients cannot forge IDs.
func IssueVoterToken(secret string) string {
	id := uuid.NewString()
	sig := signVoterID(id, secret)
	return id + "." + sig
}

// VerifyVoterToken validates the HMAC signature of a voter token in constant time.
func VerifyVoterToken(token, secret string) (string, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", false
	}
	expected := signVoterID(parts[0], secret)
	providedBytes, err := hex.DecodeString(parts[1])
	if err != nil {
		return "", false
	}
	expectedBytes, err := hex.DecodeString(expected)
	if err != nil {
		return "", false
	}
	if !hmac.Equal(providedBytes, expectedBytes) {
		return "", false
	}
	return parts[0], true
}

// HashVoterID returns a deterministic SHA-256 hash of a voter ID for storage in Redis/MongoDB.
func HashVoterID(voterID string) string {
	sum := sha256.Sum256([]byte(voterID))
	return hex.EncodeToString(sum[:])
}

func signVoterID(voterID, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(voterID))
	return hex.EncodeToString(mac.Sum(nil))
}
