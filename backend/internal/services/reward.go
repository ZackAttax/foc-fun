package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/b-j-roberts/foc-fun/backend/internal/config"
	"github.com/b-j-roberts/foc-fun/backend/internal/db"
	"github.com/b-j-roberts/foc-fun/backend/internal/models"
	"github.com/b-j-roberts/foc-fun/backend/internal/nonce"
	"github.com/b-j-roberts/foc-fun/backend/internal/recall"
)

// RewardService handles reward claim operations
type RewardService struct {
	NonceSecretKey string
	TTLMinutes     int
	RecallService  *recall.RecallService
}

// NewRewardService creates a new reward service
func NewRewardService(secretKey string, ttlMinutes int) *RewardService {
	// Create recall policy from config
	policy := &recall.RecallPolicy{
		ClaimedRewardBit:   config.Conf.PlayIntegrity.ClaimedRewardBit,
		ManualAbuseFlagBit: config.Conf.PlayIntegrity.ManualAbuseFlagBit,
		CoolDownActiveBit:  config.Conf.PlayIntegrity.CoolDownActiveBit,
		EnableDeviceRecall: config.Conf.PlayIntegrity.EnableDeviceRecall,
		RequireRecallCheck: config.Conf.PlayIntegrity.EnableDeviceRecall,
	}

	// Create Play Integrity client
	var client recall.PlayIntegrityClientInterface
	if config.Conf.PlayIntegrity.EnableDeviceRecall && config.Conf.PlayIntegrity.ServiceAccountKey != "" {
		client = recall.NewPlayIntegrityClient(
			config.Conf.PlayIntegrity.PackageName,
			config.Conf.PlayIntegrity.ServiceAccountKey,
		)
	} else {
		// Use mock client for development/testing
		client = &recall.MockPlayIntegrityClient{}
	}

	// Create recall service
	recallService := recall.NewRecallService(client, policy)

	return &RewardService{
		NonceSecretKey: secretKey,
		TTLMinutes:     ttlMinutes,
		RecallService:  recallService,
	}
}

// GenerateNonceForUser generates a nonce for a user and stores it in the database
func (rs *RewardService) GenerateNonceForUser(userID, packageName string) (string, error) {
	// Generate nonce data
	nonceData, err := nonce.GenerateNonce(userID, packageName)
	if err != nil {
		return "", fmt.Errorf("failed to generate nonce: %w", err)
	}

	// Encode the nonce
	encodedNonce, err := nonce.EncodeNonce(nonceData, rs.NonceSecretKey)
	if err != nil {
		return "", fmt.Errorf("failed to encode nonce: %w", err)
	}

	// Create nonce ID (hash of the encoded nonce for database storage)
	nonceID := rs.hashString(encodedNonce)

	// Calculate expiration time
	expiresAt := time.Now().Add(time.Duration(rs.TTLMinutes) * time.Minute)

	// Store nonce in database
	query := `
		INSERT INTO nonces (nonce_id, issued_at, expires_at, status)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (nonce_id) DO NOTHING
	`
	_, err = db.Db.Postgres.Exec(context.Background(), query, nonceID, nonceData.Timestamp, expiresAt, models.NonceStatusIssued)
	if err != nil {
		return "", fmt.Errorf("failed to store nonce in database: %w", err)
	}

	return encodedNonce, nil
}

// ValidateAndUseNonce validates a nonce and marks it as used
func (rs *RewardService) ValidateAndUseNonce(encodedNonce string) (*nonce.NonceData, error) {
	// Decode and validate the nonce
	nonceData, err := nonce.DecodeNonce(encodedNonce, rs.NonceSecretKey)
	if err != nil {
		return nil, fmt.Errorf("failed to decode nonce: %w", err)
	}

	// Validate TTL
	if err := nonce.ValidateNonceTTL(nonceData, rs.TTLMinutes); err != nil {
		return nil, fmt.Errorf("nonce validation failed: %w", err)
	}

	// Validate purpose
	if err := nonce.ValidateNoncePurpose(nonceData, "reward-claim"); err != nil {
		return nil, fmt.Errorf("nonce validation failed: %w", err)
	}

	// Create nonce ID for database lookup
	nonceID := rs.hashString(encodedNonce)

	// Check if nonce exists and is still valid in database
	query := `SELECT id, nonce_id, issued_at, expires_at, status FROM nonces WHERE nonce_id = $1`
	dbNonce, err := db.PostgresQueryOne[models.Nonce](query, nonceID)
	if err != nil {
		return nil, fmt.Errorf("nonce not found in database: %w", err)
	}

	// Check if nonce is already used
	if dbNonce.Status == models.NonceStatusUsed {
		return nil, fmt.Errorf("nonce already used")
	}

	// Check if nonce is expired
	if dbNonce.Status == models.NonceStatusExpired || time.Now().After(dbNonce.ExpiresAt) {
		return nil, fmt.Errorf("nonce expired")
	}

	// Mark nonce as used
	updateQuery := `UPDATE nonces SET status = $1 WHERE nonce_id = $2`
	_, err = db.Db.Postgres.Exec(context.Background(), updateQuery, models.NonceStatusUsed, nonceID)
	if err != nil {
		return nil, fmt.Errorf("failed to mark nonce as used: %w", err)
	}

	return nonceData, nil
}

// CheckUserClaimed checks if a user has already claimed a reward
func (rs *RewardService) CheckUserClaimed(userID string) (bool, error) {
	query := `SELECT COUNT(*) FROM reward_claims WHERE user_id = $1`
	var count int
	err := db.Db.Postgres.QueryRow(context.Background(), query, userID).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("failed to check user claim status: %w", err)
	}
	return count > 0, nil
}

// CreateRewardClaim creates a new reward claim record
func (rs *RewardService) CreateRewardClaim(userID, integritySummary, tokenHash string) error {
	query := `
		INSERT INTO reward_claims (user_id, claimed_at, integrity_summary, token_hash)
		VALUES ($1, $2, $3, $4)
	`
	_, err := db.Db.Postgres.Exec(context.Background(), query, userID, time.Now(), integritySummary, tokenHash)
	if err != nil {
		return fmt.Errorf("failed to create reward claim: %w", err)
	}
	return nil
}

// CreateRewardClaimWithRecall creates a new reward claim record with Device Recall data
func (rs *RewardService) CreateRewardClaimWithRecall(userID, integritySummary, tokenHash string, recallBitsBefore, recallBitsAfter *recall.RecallBits, recallWriteSuccess bool, recallWriteError string) error {
	query := `
		INSERT INTO reward_claims (user_id, claimed_at, integrity_summary, token_hash, recall_bits_before, recall_bits_after, recall_write_success, recall_write_error)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	`
	_, err := db.Db.Postgres.Exec(context.Background(), query, userID, time.Now(), integritySummary, tokenHash, recallBitsBefore, recallBitsAfter, recallWriteSuccess, recallWriteError)
	if err != nil {
		return fmt.Errorf("failed to create reward claim with recall: %w", err)
	}
	return nil
}

// ProcessClaimWithDeviceRecall processes a reward claim with Device Recall validation
func (rs *RewardService) ProcessClaimWithDeviceRecall(ctx context.Context, userID, integrityToken, integritySummary, tokenHash string, recallData *recall.DeviceRecallData) (*recall.RecallValidationResult, error) {
	// Process claim with recall validation
	validation, err := rs.RecallService.ProcessClaimWithRecall(ctx, integrityToken, recallData)
	if err != nil {
		return nil, fmt.Errorf("failed to process claim with recall: %w", err)
	}

	// If validation failed, return the result
	if !validation.Valid {
		return validation, nil
	}

	// Create the reward claim with recall data
	var recallBitsBefore, recallBitsAfter *recall.RecallBits
	var recallWriteSuccess bool
	var recallWriteError string

	if recallData != nil {
		recallBitsBefore = &recallData.Bits

		// If we wrote recall bits, capture the new state
		policy := rs.RecallService.GetPolicy()
		if policy.EnableDeviceRecall {
			// The recall service would have written the bits, so we need to construct the "after" state
			recallBitsAfter = &recall.RecallBits{
				BitFirst:  recallData.Bits.BitFirst,
				BitSecond: recallData.Bits.BitSecond,
				BitThird:  recallData.Bits.BitThird,
			}

			// Update the appropriate bit based on policy
			switch policy.ClaimedRewardBit {
			case 1:
				recallBitsAfter.BitFirst = true
			case 2:
				recallBitsAfter.BitSecond = true
			case 3:
				recallBitsAfter.BitThird = true
			}

			recallWriteSuccess = true // Assume success if we got here
		}
	}

	// Create the reward claim
	err = rs.CreateRewardClaimWithRecall(userID, integritySummary, tokenHash, recallBitsBefore, recallBitsAfter, recallWriteSuccess, recallWriteError)
	if err != nil {
		return nil, fmt.Errorf("failed to create reward claim: %w", err)
	}

	// Log the recall operation
	policy := rs.RecallService.GetPolicy()
	if recallData != nil && policy.EnableDeviceRecall {
		rs.logRecallOperation(ctx, userID, integrityToken, recallBitsBefore, recallBitsAfter, recallWriteSuccess, recallWriteError)
	}

	return validation, nil
}

// logRecallOperation logs a Device Recall operation
func (rs *RewardService) logRecallOperation(ctx context.Context, userID, integrityToken string, recallBitsBefore, recallBitsAfter *recall.RecallBits, writeSuccess bool, writeError string) {
	// Hash the integrity token for logging
	tokenHash := rs.hashString(integrityToken)

	query := `
		INSERT INTO device_recall_log (user_id, integrity_token_hash, recall_bits_before, recall_bits_after, write_success, write_error, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	_, err := db.Db.Postgres.Exec(ctx, query, userID, tokenHash, recallBitsBefore, recallBitsAfter, writeSuccess, writeError, time.Now())
	if err != nil {
		// Log error but don't fail the claim
		fmt.Printf("Warning: Failed to log recall operation: %v\n", err)
	}
}

// GetDeviceFingerprint gets or creates a device fingerprint record
func (rs *RewardService) GetDeviceFingerprint(fingerprintHash string) (*models.DeviceFingerprint, error) {
	// Try to get existing fingerprint
	query := `SELECT id, fingerprint_hash, first_seen_at, last_seen_at, claim_count FROM device_fingerprints WHERE fingerprint_hash = $1`
	fingerprint, err := db.PostgresQueryOne[models.DeviceFingerprint](query, fingerprintHash)
	if err == nil {
		// Update last_seen_at
		updateQuery := `UPDATE device_fingerprints SET last_seen_at = $1 WHERE fingerprint_hash = $2`
		db.Db.Postgres.Exec(context.Background(), updateQuery, time.Now(), fingerprintHash)
		return fingerprint, nil
	}

	// Create new fingerprint
	insertQuery := `
		INSERT INTO device_fingerprints (fingerprint_hash, first_seen_at, last_seen_at, claim_count)
		VALUES ($1, $2, $3, $4)
		RETURNING id, fingerprint_hash, first_seen_at, last_seen_at, claim_count
	`
	fingerprint, err = db.PostgresQueryOne[models.DeviceFingerprint](insertQuery, fingerprintHash, time.Now(), time.Now(), 0)
	if err != nil {
		return nil, fmt.Errorf("failed to create device fingerprint: %w", err)
	}

	return fingerprint, nil
}

// IncrementDeviceClaimCount increments the claim count for a device fingerprint
func (rs *RewardService) IncrementDeviceClaimCount(fingerprintHash string) error {
	query := `UPDATE device_fingerprints SET claim_count = claim_count + 1, last_seen_at = $1 WHERE fingerprint_hash = $2`
	_, err := db.Db.Postgres.Exec(context.Background(), query, time.Now(), fingerprintHash)
	if err != nil {
		return fmt.Errorf("failed to increment device claim count: %w", err)
	}
	return nil
}

// CheckDeviceRateLimit checks if a device has exceeded the rate limit
func (rs *RewardService) CheckDeviceRateLimit(fingerprintHash string, maxClaimsPerDay int) (bool, error) {
	// Check claims made in the last 24 hours
	query := `
		SELECT claim_count FROM device_fingerprints 
		WHERE fingerprint_hash = $1 AND first_seen_at > NOW() - INTERVAL '24 hours'
	`
	var count int
	err := db.Db.Postgres.QueryRow(context.Background(), query, fingerprintHash).Scan(&count)
	if err != nil {
		// If no record found, it's not rate limited
		return false, nil
	}
	return count >= maxClaimsPerDay, nil
}

// CleanupExpiredNonces removes expired nonces from the database
func (rs *RewardService) CleanupExpiredNonces() error {
	query := `
		UPDATE nonces 
		SET status = $1 
		WHERE expires_at < NOW() AND status = $2
	`
	_, err := db.Db.Postgres.Exec(context.Background(), query, models.NonceStatusExpired, models.NonceStatusIssued)
	if err != nil {
		return fmt.Errorf("failed to cleanup expired nonces: %w", err)
	}
	return nil
}

// hashString creates a SHA256 hash of a string
func (rs *RewardService) hashString(input string) string {
	hash := sha256.Sum256([]byte(input))
	return hex.EncodeToString(hash[:])
}
