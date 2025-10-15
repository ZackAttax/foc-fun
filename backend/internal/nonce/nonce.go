package nonce

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"time"
)

// NonceData represents the data structure for a nonce
type NonceData struct {
	UserID      string `json:"userId"`
	PackageName string `json:"packageName"`
	Timestamp   int64  `json:"ts"`      // issued-at in milliseconds
	Random      string `json:"rand"`    // 128-bit random string
	Purpose     string `json:"purpose"` // "reward-claim"
}

// NonceEnvelope represents the signed nonce envelope
type NonceEnvelope struct {
	Data      NonceData `json:"data"`
	Signature string    `json:"signature"`
}

// GenerateNonce creates a new nonce with the given parameters
func GenerateNonce(userID, packageName string) (*NonceData, error) {
	// Generate 128-bit random string (16 bytes = 128 bits)
	randomBytes := make([]byte, 16)
	_, err := rand.Read(randomBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to generate random bytes: %w", err)
	}

	// Convert to base64url encoding
	randomStr := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(randomBytes)

	return &NonceData{
		UserID:      userID,
		PackageName: packageName,
		Timestamp:   time.Now().UnixMilli(),
		Random:      randomStr,
		Purpose:     "reward-claim",
	}, nil
}

// EncodeNonce encodes a nonce to base64url with HMAC signature
func EncodeNonce(nonce *NonceData, secretKey string) (string, error) {
	// Create the envelope
	envelope := NonceEnvelope{
		Data:      *nonce,
		Signature: "",
	}

	// Serialize the data for signing
	dataBytes, err := json.Marshal(nonce)
	if err != nil {
		return "", fmt.Errorf("failed to marshal nonce data: %w", err)
	}

	// Create HMAC signature
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write(dataBytes)
	signature := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(h.Sum(nil))

	envelope.Signature = signature

	// Encode the entire envelope to base64url
	envelopeBytes, err := json.Marshal(envelope)
	if err != nil {
		return "", fmt.Errorf("failed to marshal envelope: %w", err)
	}

	encoded := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(envelopeBytes)
	return encoded, nil
}

// DecodeNonce decodes and validates a nonce from base64url
func DecodeNonce(encodedNonce, secretKey string) (*NonceData, error) {
	// Decode from base64url
	envelopeBytes, err := base64.URLEncoding.WithPadding(base64.NoPadding).DecodeString(encodedNonce)
	if err != nil {
		return nil, fmt.Errorf("failed to decode base64url: %w", err)
	}

	// Unmarshal the envelope
	var envelope NonceEnvelope
	if err := json.Unmarshal(envelopeBytes, &envelope); err != nil {
		return nil, fmt.Errorf("failed to unmarshal envelope: %w", err)
	}

	// Verify the signature
	dataBytes, err := json.Marshal(envelope.Data)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal nonce data for verification: %w", err)
	}

	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write(dataBytes)
	expectedSignature := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(h.Sum(nil))

	if !hmac.Equal([]byte(envelope.Signature), []byte(expectedSignature)) {
		return nil, fmt.Errorf("invalid signature")
	}

	return &envelope.Data, nil
}

// ValidateNonceTTL checks if a nonce is still valid based on TTL
func ValidateNonceTTL(nonce *NonceData, ttlMinutes int) error {
	issuedAt := time.UnixMilli(nonce.Timestamp)
	expiresAt := issuedAt.Add(time.Duration(ttlMinutes) * time.Minute)

	if time.Now().After(expiresAt) {
		return fmt.Errorf("nonce expired at %v", expiresAt)
	}

	return nil
}

// ValidateNoncePurpose checks if the nonce has the correct purpose
func ValidateNoncePurpose(nonce *NonceData, expectedPurpose string) error {
	if nonce.Purpose != expectedPurpose {
		return fmt.Errorf("invalid purpose: expected %s, got %s", expectedPurpose, nonce.Purpose)
	}
	return nil
}
