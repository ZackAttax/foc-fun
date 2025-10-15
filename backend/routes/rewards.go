package routes

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"

	"github.com/b-j-roberts/foc-fun/backend/internal/config"
	"github.com/b-j-roberts/foc-fun/backend/internal/recall"
	"github.com/b-j-roberts/foc-fun/backend/internal/services"
	"github.com/b-j-roberts/foc-fun/backend/internal/utils"
	routeutils "github.com/b-j-roberts/foc-fun/backend/routes/utils"
)

// RewardRoutes handles reward-related endpoints
type RewardRoutes struct {
	rewardService *services.RewardService
}

// NewRewardRoutes creates a new reward routes instance
func NewRewardRoutes() *RewardRoutes {
	// Get configuration from config or environment variables
	secretKey := config.Conf.Reward.NonceSecretKey
	if secretKey == "" {
		secretKey = os.Getenv("NONCE_SECRET_KEY")
		if secretKey == "" {
			secretKey = "default-secret-key-change-in-production" // Fallback for development
		}
	}

	ttlMinutes := config.Conf.Reward.NonceTTLMinutes
	if ttlMinutes == 0 {
		if ttlStr := os.Getenv("NONCE_TTL_MINUTES"); ttlStr != "" {
			if parsed, err := strconv.Atoi(ttlStr); err == nil {
				ttlMinutes = parsed
			}
		}
		if ttlMinutes == 0 {
			ttlMinutes = 5 // Default TTL of 5 minutes
		}
	}

	return &RewardRoutes{
		rewardService: services.NewRewardService(secretKey, ttlMinutes),
	}
}

// GenerateNonceRequest represents the request to generate a nonce
type GenerateNonceRequest struct {
	UserID      string `json:"user_id"`
	PackageName string `json:"package_name"`
}

// GenerateNonceResponse represents the response for nonce generation
type GenerateNonceResponse struct {
	Nonce string `json:"nonce"`
}

// ClaimRewardRequest represents the request to claim a reward
type ClaimRewardRequest struct {
	Nonce             string                   `json:"nonce"`
	UserID            string                   `json:"user_id"`
	IntegritySummary  string                   `json:"integrity_summary"`
	TokenHash         string                   `json:"token_hash"`
	DeviceFingerprint string                   `json:"device_fingerprint"`
	IntegrityToken    string                   `json:"integrity_token,omitempty"`
	RecallData        *recall.DeviceRecallData `json:"recall_data,omitempty"`
}

// ClaimRewardResponse represents the response for reward claiming
type ClaimRewardResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error   string `json:"error"`
	Message string `json:"message"`
}

// GenerateNonceHandler handles nonce generation requests
func (rr *RewardRoutes) GenerateNonceHandler(w http.ResponseWriter, r *http.Request) {
	routeutils.SetupHeaders(w)

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req GenerateNonceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response := ErrorResponse{
			Error:   "invalid_request",
			Message: "Failed to decode request body",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Validate required fields
	if req.UserID == "" || req.PackageName == "" {
		response := ErrorResponse{
			Error:   "missing_fields",
			Message: "user_id and package_name are required",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Check if user has already claimed
	alreadyClaimed, err := rr.rewardService.CheckUserClaimed(req.UserID)
	if err != nil {
		response := ErrorResponse{
			Error:   "database_error",
			Message: "Failed to check user claim status",
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	if alreadyClaimed {
		response := ErrorResponse{
			Error:   "already_claimed",
			Message: "User has already claimed a reward",
		}
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Generate nonce
	nonce, err := rr.rewardService.GenerateNonceForUser(req.UserID, req.PackageName)
	if err != nil {
		response := ErrorResponse{
			Error:   "nonce_generation_failed",
			Message: "Failed to generate nonce",
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	response := GenerateNonceResponse{
		Nonce: nonce,
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// ClaimRewardHandler handles reward claiming requests
func (rr *RewardRoutes) ClaimRewardHandler(w http.ResponseWriter, r *http.Request) {
	routeutils.SetupHeaders(w)

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ClaimRewardRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response := ErrorResponse{
			Error:   "invalid_request",
			Message: "Failed to decode request body",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Validate required fields
	if req.Nonce == "" || req.UserID == "" || req.IntegritySummary == "" || req.TokenHash == "" {
		response := ErrorResponse{
			Error:   "missing_fields",
			Message: "nonce, user_id, integrity_summary, and token_hash are required",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Generate device fingerprint if not provided
	deviceFingerprint := req.DeviceFingerprint
	if deviceFingerprint == "" {
		fingerprint, err := utils.GenerateDeviceFingerprint(r)
		if err != nil {
			// Log error but don't fail the request
			fmt.Printf("Warning: Failed to generate device fingerprint: %v\n", err)
		} else {
			deviceFingerprint = fingerprint
		}
	}

	// Check device rate limit if fingerprint is available
	if deviceFingerprint != "" {
		maxClaims := config.Conf.Reward.MaxClaimsPerDevice
		if maxClaims == 0 {
			maxClaims = 3 // Default max claims per device
		}
		rateLimited, err := rr.rewardService.CheckDeviceRateLimit(deviceFingerprint, maxClaims)
		if err != nil {
			response := ErrorResponse{
				Error:   "database_error",
				Message: "Failed to check device rate limit",
			}
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(response)
			return
		}

		if rateLimited {
			response := ErrorResponse{
				Error:   "rate_limited",
				Message: "Device has exceeded daily claim limit",
			}
			w.WriteHeader(http.StatusTooManyRequests)
			json.NewEncoder(w).Encode(response)
			return
		}
	}

	// Validate and use nonce
	nonceData, err := rr.rewardService.ValidateAndUseNonce(req.Nonce)
	if err != nil {
		response := ErrorResponse{
			Error:   "invalid_nonce",
			Message: fmt.Sprintf("Nonce validation failed: %v", err),
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Verify user ID matches nonce
	if nonceData.UserID != req.UserID {
		response := ErrorResponse{
			Error:   "user_mismatch",
			Message: "User ID does not match nonce",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Check if user has already claimed (double-check)
	alreadyClaimed, err := rr.rewardService.CheckUserClaimed(req.UserID)
	if err != nil {
		response := ErrorResponse{
			Error:   "database_error",
			Message: "Failed to check user claim status",
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	if alreadyClaimed {
		response := ErrorResponse{
			Error:   "already_claimed",
			Message: "User has already claimed a reward",
		}
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Process claim with Device Recall if available
	var validation *recall.RecallValidationResult
	if req.IntegrityToken != "" && req.RecallData != nil {
		// Use Device Recall validation
		validation, err = rr.rewardService.ProcessClaimWithDeviceRecall(r.Context(), req.UserID, req.IntegrityToken, req.IntegritySummary, req.TokenHash, req.RecallData)
		if err != nil {
			response := ErrorResponse{
				Error:   "recall_processing_failed",
				Message: "Failed to process claim with Device Recall",
			}
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(response)
			return
		}

		// Check if Device Recall validation failed
		if !validation.Valid {
			response := ErrorResponse{
				Error:   validation.Reason,
				Message: getRecallErrorMessage(validation),
			}
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(response)
			return
		}
	} else {
		// Fallback to regular claim processing
		err = rr.rewardService.CreateRewardClaim(req.UserID, req.IntegritySummary, req.TokenHash)
		if err != nil {
			response := ErrorResponse{
				Error:   "claim_failed",
				Message: "Failed to create reward claim",
			}
			w.WriteHeader(http.StatusInternalServerError)
			json.NewEncoder(w).Encode(response)
			return
		}
	}

	// Update device fingerprint if available
	if deviceFingerprint != "" {
		rr.rewardService.IncrementDeviceClaimCount(deviceFingerprint)
	}

	response := ClaimRewardResponse{
		Success: true,
		Message: "Reward claimed successfully",
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// getRecallErrorMessage returns a user-friendly error message for recall validation failures
func getRecallErrorMessage(validation *recall.RecallValidationResult) string {
	switch validation.Reason {
	case "device_already_claimed":
		return "This device has already claimed a reward"
	case "device_abuse_flagged":
		return "This device has been flagged for abuse"
	case "device_cooldown_active":
		return "This device is in a cooldown period"
	case "recall_write_failed":
		return "Failed to update device status, but claim was processed"
	default:
		return "Device validation failed"
	}
}

// GetClaimStatusHandler handles checking if a user has claimed a reward
func (rr *RewardRoutes) GetClaimStatusHandler(w http.ResponseWriter, r *http.Request) {
	routeutils.SetupHeaders(w)

	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	userID := r.URL.Query().Get("user_id")
	if userID == "" {
		response := ErrorResponse{
			Error:   "missing_user_id",
			Message: "user_id query parameter is required",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	claimed, err := rr.rewardService.CheckUserClaimed(userID)
	if err != nil {
		response := ErrorResponse{
			Error:   "database_error",
			Message: "Failed to check user claim status",
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	response := map[string]interface{}{
		"user_id": userID,
		"claimed": claimed,
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// CleanupNoncesHandler handles cleanup of expired nonces (admin endpoint)
func (rr *RewardRoutes) CleanupNoncesHandler(w http.ResponseWriter, r *http.Request) {
	routeutils.SetupHeaders(w)

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	err := rr.rewardService.CleanupExpiredNonces()
	if err != nil {
		response := ErrorResponse{
			Error:   "cleanup_failed",
			Message: "Failed to cleanup expired nonces",
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	response := map[string]string{
		"message": "Expired nonces cleaned up successfully",
	}
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// ResetDeviceRecallHandler handles resetting device recall bits (admin endpoint)
func (rr *RewardRoutes) ResetDeviceRecallHandler(w http.ResponseWriter, r *http.Request) {
	routeutils.SetupHeaders(w)

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		IntegrityToken string                   `json:"integrity_token"`
		RecallData     *recall.DeviceRecallData `json:"recall_data"`
		ResetClaimed   bool                     `json:"reset_claimed"`
	}

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response := ErrorResponse{
			Error:   "invalid_request",
			Message: "Failed to decode request body",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	if req.IntegrityToken == "" || req.RecallData == nil {
		response := ErrorResponse{
			Error:   "missing_fields",
			Message: "integrity_token and recall_data are required",
		}
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(response)
		return
	}

	// Reset device recall
	writeResponse, err := rr.rewardService.RecallService.ResetDeviceRecall(r.Context(), req.IntegrityToken, req.RecallData, req.ResetClaimed)
	if err != nil {
		response := ErrorResponse{
			Error:   "reset_failed",
			Message: "Failed to reset device recall",
		}
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(response)
		return
	}

	response := map[string]interface{}{
		"success": writeResponse.Success,
		"message": writeResponse.Message,
	}
	if writeResponse.Error != "" {
		response["error"] = writeResponse.Error
	}

	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(response)
}

// InitRewardRoutes initializes reward routes
func InitRewardRoutes() {
	rewardRoutes := NewRewardRoutes()

	http.HandleFunc("/api/rewards/generate-nonce", rewardRoutes.GenerateNonceHandler)
	http.HandleFunc("/api/rewards/claim", rewardRoutes.ClaimRewardHandler)
	http.HandleFunc("/api/rewards/status", rewardRoutes.GetClaimStatusHandler)
	http.HandleFunc("/api/rewards/cleanup-nonces", rewardRoutes.CleanupNoncesHandler)
	http.HandleFunc("/api/rewards/reset-device-recall", rewardRoutes.ResetDeviceRecallHandler)
}
