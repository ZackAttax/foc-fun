package models

import (
	"time"

	"github.com/b-j-roberts/foc-fun/backend/internal/recall"
)

// RewardClaim represents a reward claim record
type RewardClaim struct {
	ID                 int                `json:"id" db:"id"`
	UserID             string             `json:"user_id" db:"user_id"`
	ClaimedAt          time.Time          `json:"claimed_at" db:"claimed_at"`
	IntegritySummary   string             `json:"integrity_summary" db:"integrity_summary"`
	TokenHash          string             `json:"token_hash" db:"token_hash"`
	RecallBitsBefore   *recall.RecallBits `json:"recall_bits_before" db:"recall_bits_before"`
	RecallBitsAfter    *recall.RecallBits `json:"recall_bits_after" db:"recall_bits_after"`
	RecallWriteSuccess bool               `json:"recall_write_success" db:"recall_write_success"`
	RecallWriteError   string             `json:"recall_write_error" db:"recall_write_error"`
}

// Nonce represents a nonce record
type Nonce struct {
	ID        int       `json:"id" db:"id"`
	NonceID   string    `json:"nonce_id" db:"nonce_id"`
	IssuedAt  time.Time `json:"issued_at" db:"issued_at"`
	ExpiresAt time.Time `json:"expires_at" db:"expires_at"`
	Status    string    `json:"status" db:"status"`
}

// DeviceFingerprint represents a device fingerprint record
type DeviceFingerprint struct {
	ID              int       `json:"id" db:"id"`
	FingerprintHash string    `json:"fingerprint_hash" db:"fingerprint_hash"`
	FirstSeenAt     time.Time `json:"first_seen_at" db:"first_seen_at"`
	LastSeenAt      time.Time `json:"last_seen_at" db:"last_seen_at"`
	ClaimCount      int       `json:"claim_count" db:"claim_count"`
}

// DeviceRecallLog represents a device recall operation log
type DeviceRecallLog struct {
	ID                 int                `json:"id" db:"id"`
	UserID             string             `json:"user_id" db:"user_id"`
	IntegrityTokenHash string             `json:"integrity_token_hash" db:"integrity_token_hash"`
	RecallBitsBefore   *recall.RecallBits `json:"recall_bits_before" db:"recall_bits_before"`
	RecallBitsAfter    *recall.RecallBits `json:"recall_bits_after" db:"recall_bits_after"`
	WriteSuccess       bool               `json:"write_success" db:"write_success"`
	WriteError         string             `json:"write_error" db:"write_error"`
	CreatedAt          time.Time          `json:"created_at" db:"created_at"`
}

// NonceStatus represents the possible statuses for a nonce
const (
	NonceStatusIssued  = "issued"
	NonceStatusUsed    = "used"
	NonceStatusExpired = "expired"
)
