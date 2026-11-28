package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"golang.org/x/crypto/argon2"

	"github.com/tulpar/tulpar-bg/internal/config"
)

const (
	saltBytes = 16
	keyBytes  = 32
)

// PasswordHasher hashes and verifies passwords using Argon2id with configurable cost parameters.
type PasswordHasher struct {
	memoryKB    uint32
	iterations  uint32
	parallelism uint8
	dummyHash   string
}

// NewPasswordHasher creates a PasswordHasher and precomputes a dummy PHC hash matching its parameters.
func NewPasswordHasher(cfg config.Argon2) *PasswordHasher {
	h := &PasswordHasher{
		memoryKB:    cfg.MemoryKB,
		iterations:  cfg.Iterations,
		parallelism: cfg.Parallelism,
	}
	// Precompute a valid dummy hash for timing-safe login rejection on unknown accounts.
	dummy, err := h.Hash("dummy-constant-time-secret-value")
	if err == nil {
		h.dummyHash = dummy
	}
	return h
}

// Hash derives an Argon2id PHC-encoded password hash.
func (h *PasswordHasher) Hash(password string) (string, error) {
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("generate password salt: %w", err)
	}

	derived := argon2.IDKey([]byte(password), salt, h.iterations, h.memoryKB, h.parallelism, keyBytes)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(derived)

	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, h.memoryKB, h.iterations, h.parallelism, b64Salt, b64Hash), nil
}

// Verify checks whether password matches the encoded PHC Argon2id hash.
func (h *PasswordHasher) Verify(password, encodedHash string) (bool, error) {
	params, salt, expected, err := decodePHC(encodedHash)
	if err != nil {
		return false, err
	}

	keyLen := uint32(len(expected)) //nolint:gosec // decoded hash length fits uint32
	actual := argon2.IDKey([]byte(password), salt, params.iterations, params.memoryKB, params.parallelism, keyLen)
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

// DummyVerify runs an Argon2id verification against the precomputed dummy hash
// to mitigate user-enumeration timing side channels when an email does not exist.
func (h *PasswordHasher) DummyVerify(password string) {
	if h.dummyHash != "" {
		_, _ = h.Verify(password, h.dummyHash)
	}
}

// NeedsRehash reports whether encodedHash uses older Argon2id cost parameters than configured.
func (h *PasswordHasher) NeedsRehash(encodedHash string) bool {
	params, _, _, err := decodePHC(encodedHash)
	if err != nil {
		return false
	}
	return params.memoryKB != h.memoryKB ||
		params.iterations != h.iterations ||
		params.parallelism != h.parallelism
}

type phcParams struct {
	memoryKB    uint32
	iterations  uint32
	parallelism uint8
}

func decodePHC(encoded string) (phcParams, []byte, []byte, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return phcParams{}, nil, nil, errors.New("invalid argon2id PHC format")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return phcParams{}, nil, nil, errors.New("unsupported argon2id version")
	}

	var params phcParams
	for _, kv := range strings.Split(parts[3], ",") {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			return phcParams{}, nil, nil, errors.New("invalid argon2id parameter segment")
		}
		parsed, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return phcParams{}, nil, nil, fmt.Errorf("parse argon2id param %s: %w", k, err)
		}
		switch k {
		case "m":
			params.memoryKB = uint32(parsed)
		case "t":
			params.iterations = uint32(parsed)
		case "p":
			params.parallelism = uint8(min(parsed, 255))
		}
	}

	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return phcParams{}, nil, nil, fmt.Errorf("decode argon2id salt: %w", err)
	}
	hash, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return phcParams{}, nil, nil, fmt.Errorf("decode argon2id digest: %w", err)
	}

	return params, salt, hash, nil
}
