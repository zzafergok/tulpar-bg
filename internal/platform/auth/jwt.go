package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/tulpar/tulpar-bg/internal/config"
)

// Supported single-purpose action token types.
const (
	PurposeVerifyEmail   = "verify_email"
	PurposeResetPassword = "reset_password"
)

type accessClaims struct {
	Role      string `json:"role"`
	SessionID string `json:"sid"`
	jwt.RegisteredClaims
}

type actionClaims struct {
	Purpose string `json:"purpose"`
	jwt.RegisteredClaims
}

// TokenManager issues and validates JWT access/action tokens and opaque refresh tokens.
type TokenManager struct {
	accessSecret  []byte
	refreshSecret []byte
	accessTTL     time.Duration
	refreshTTL    time.Duration
	issuer        string
	nowFn         func() time.Time
}

// NewTokenManager builds a TokenManager using cfg and clock function.
func NewTokenManager(cfg config.JWT, nowFn func() time.Time) *TokenManager {
	if nowFn == nil {
		nowFn = func() time.Time { return time.Now().UTC() }
	}
	return &TokenManager{
		accessSecret:  []byte(cfg.AccessSecret),
		refreshSecret: []byte(cfg.RefreshSecret),
		accessTTL:     cfg.AccessTTL,
		refreshTTL:    cfg.RefreshTTL,
		issuer:        cfg.Issuer,
		nowFn:         nowFn,
	}
}

// RefreshTTL returns the configured lifetime for refresh sessions.
func (m *TokenManager) RefreshTTL() time.Duration {
	return m.refreshTTL
}

// AccessTTL returns the configured lifetime for access JWTs.
func (m *TokenManager) AccessTTL() time.Duration {
	return m.accessTTL
}

// SignAccessToken mints an HS256 JWT containing user ID, role, and session ID.
func (m *TokenManager) SignAccessToken(userID, sessionID uuid.UUID, role string) (string, error) {
	now := m.nowFn()
	claims := accessClaims{
		Role:      role,
		SessionID: sessionID.String(),
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(m.accessSecret)
	if err != nil {
		return "", fmt.Errorf("sign access jwt: %w", err)
	}
	return signed, nil
}

// VerifyAccessToken validates signature, algorithm, issuer, and expiry of an access JWT.
func (m *TokenManager) VerifyAccessToken(raw string) (Claims, error) {
	token, err := jwt.ParseWithClaims(
		raw,
		&accessClaims{},
		func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
			}
			return m.accessSecret, nil
		},
		jwt.WithIssuer(m.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(m.nowFn),
	)
	if err != nil {
		return Claims{}, fmt.Errorf("verify access jwt: %w", err)
	}

	parsed, ok := token.Claims.(*accessClaims)
	if !ok || !token.Valid {
		return Claims{}, errors.New("invalid access jwt claims")
	}

	userID, err := uuid.Parse(parsed.Subject)
	if err != nil {
		return Claims{}, fmt.Errorf("parse jwt subject: %w", err)
	}
	sessionID, err := uuid.Parse(parsed.SessionID)
	if err != nil {
		return Claims{}, fmt.Errorf("parse jwt session id: %w", err)
	}

	return Claims{
		UserID:    userID,
		SessionID: sessionID,
		Role:      parsed.Role,
	}, nil
}

// GenerateOpaqueToken creates a 32-byte URL-safe random token and its SHA-256 hex digest.
func (m *TokenManager) GenerateOpaqueToken() (raw string, hash string, err error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", "", fmt.Errorf("generate opaque token: %w", err)
	}
	raw = base64.RawURLEncoding.EncodeToString(buf)
	return raw, m.HashToken(raw), nil
}

// HashToken returns a deterministic keyed SHA-256 hex digest of a raw opaque token.
func (m *TokenManager) HashToken(raw string) string {
	h := sha256.New()
	h.Write(m.refreshSecret)
	h.Write([]byte(raw))
	return hex.EncodeToString(h.Sum(nil))
}

// CompareTokenHash compares two hex digests in constant time.
func CompareTokenHash(expectedHash, rawDigest string) bool {
	if len(expectedHash) != len(rawDigest) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expectedHash), []byte(rawDigest)) == 1
}

// SignActionToken issues a short-lived single-purpose token (verify_email or reset_password).
func (m *TokenManager) SignActionToken(userID uuid.UUID, purpose string, ttl time.Duration) (string, error) {
	now := m.nowFn()
	claims := actionClaims{
		Purpose: purpose,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    m.issuer,
			Subject:   userID.String(),
			ID:        uuid.NewString(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(m.refreshSecret)
	if err != nil {
		return "", fmt.Errorf("sign action token: %w", err)
	}
	return signed, nil
}

// VerifyActionToken validates a single-purpose action token and returns its target user ID.
func (m *TokenManager) VerifyActionToken(raw, expectedPurpose string) (uuid.UUID, error) {
	token, err := jwt.ParseWithClaims(
		raw,
		&actionClaims{},
		func(_ *jwt.Token) (any, error) {
			return m.refreshSecret, nil
		},
		jwt.WithIssuer(m.issuer),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(m.nowFn),
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("verify action token: %w", err)
	}

	parsed, ok := token.Claims.(*actionClaims)
	if !ok || !token.Valid || parsed.Purpose != expectedPurpose {
		return uuid.Nil, errors.New("invalid action token purpose or claims")
	}

	userID, err := uuid.Parse(parsed.Subject)
	if err != nil {
		return uuid.Nil, fmt.Errorf("parse action token subject: %w", err)
	}
	return userID, nil
}
