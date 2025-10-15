package recall

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// PlayIntegrityClientInterface defines the interface for Play Integrity clients
type PlayIntegrityClientInterface interface {
	WriteRecallBits(ctx context.Context, integrityToken string, newValues *RecallWriteRequest) (*RecallWriteResponse, error)
}

// PlayIntegrityClient handles communication with Google Play Integrity API
type PlayIntegrityClient struct {
	httpClient        *http.Client
	baseURL           string
	packageName       string
	serviceAccountKey string
	accessToken       string
	tokenExpiry       time.Time
}

// NewPlayIntegrityClient creates a new Play Integrity client
func NewPlayIntegrityClient(packageName, serviceAccountKey string) *PlayIntegrityClient {
	return &PlayIntegrityClient{
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
		baseURL:           "https://playintegrity.googleapis.com/v1",
		packageName:       packageName,
		serviceAccountKey: serviceAccountKey,
	}
}

// DeviceRecallWriteRequest represents the request body for device recall write
type DeviceRecallWriteRequest struct {
	IntegrityToken string             `json:"integrityToken"`
	NewValues      RecallWriteRequest `json:"newValues"`
}

// DeviceRecallWriteResponse represents the response from device recall write
type DeviceRecallWriteResponse struct {
	Success bool   `json:"success,omitempty"`
	Error   *Error `json:"error,omitempty"`
}

// Error represents an API error response
type Error struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Status  string `json:"status"`
}

// WriteRecallBits writes recall bits to Google Play Integrity API
func (c *PlayIntegrityClient) WriteRecallBits(ctx context.Context, integrityToken string, newValues *RecallWriteRequest) (*RecallWriteResponse, error) {
	// Check if we need to refresh the access token
	if err := c.ensureValidToken(ctx); err != nil {
		return nil, fmt.Errorf("failed to ensure valid token: %w", err)
	}

	// Prepare the request
	requestBody := DeviceRecallWriteRequest{
		IntegrityToken: integrityToken,
		NewValues:      *newValues,
	}

	jsonBody, err := json.Marshal(requestBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request body: %w", err)
	}

	// Build the URL
	url := fmt.Sprintf("%s/%s/deviceRecall:write", c.baseURL, c.packageName)

	// Create the HTTP request
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.accessToken)

	// Make the request
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer resp.Body.Close()

	// Read response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response body: %w", err)
	}

	// Parse response
	var apiResponse DeviceRecallWriteResponse
	if err := json.Unmarshal(body, &apiResponse); err != nil {
		return nil, fmt.Errorf("failed to unmarshal response: %w", err)
	}

	// Check for API errors
	if resp.StatusCode >= 400 {
		if apiResponse.Error != nil {
			return nil, fmt.Errorf("API error: %s (code: %d)", apiResponse.Error.Message, apiResponse.Error.Code)
		}
		return nil, fmt.Errorf("API error: HTTP %d - %s", resp.StatusCode, string(body))
	}

	// Create our response
	response := &RecallWriteResponse{
		Success: apiResponse.Success,
	}

	if apiResponse.Error != nil {
		response.Success = false
		response.Error = apiResponse.Error.Message
		response.Message = fmt.Sprintf("API error: %s", apiResponse.Error.Message)
	}

	return response, nil
}

// ensureValidToken ensures we have a valid access token
func (c *PlayIntegrityClient) ensureValidToken(ctx context.Context) error {
	// If we have a valid token, return early
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry) {
		return nil
	}

	// TODO: Implement OAuth2 token refresh using service account key
	// This would typically involve:
	// 1. Parse the service account JSON
	// 2. Create JWT assertion
	// 3. Exchange for access token
	// 4. Store token and expiry

	// For now, return an error indicating this needs to be implemented
	return fmt.Errorf("OAuth2 token refresh not implemented - requires service account integration")
}

// MockPlayIntegrityClient is a mock client for testing/development
type MockPlayIntegrityClient struct {
	WriteRecallBitsFunc func(ctx context.Context, integrityToken string, newValues *RecallWriteRequest) (*RecallWriteResponse, error)
}

// WriteRecallBits implements the PlayIntegrityClient interface for mocking
func (m *MockPlayIntegrityClient) WriteRecallBits(ctx context.Context, integrityToken string, newValues *RecallWriteRequest) (*RecallWriteResponse, error) {
	if m.WriteRecallBitsFunc != nil {
		return m.WriteRecallBitsFunc(ctx, integrityToken, newValues)
	}

	// Default mock behavior
	return &RecallWriteResponse{
		Success: true,
		Message: "Mock write successful",
	}, nil
}

// RecallService handles recall operations with policy enforcement
type RecallService struct {
	client PlayIntegrityClientInterface
	policy *RecallPolicy
}

// NewRecallService creates a new recall service
func NewRecallService(client PlayIntegrityClientInterface, policy *RecallPolicy) *RecallService {
	return &RecallService{
		client: client,
		policy: policy,
	}
}

// GetPolicy returns the recall policy
func (rs *RecallService) GetPolicy() *RecallPolicy {
	return rs.policy
}

// ProcessClaimWithRecall processes a reward claim with recall validation and updates
func (rs *RecallService) ProcessClaimWithRecall(ctx context.Context, integrityToken string, recallData *DeviceRecallData) (*RecallValidationResult, error) {
	// Validate recall data for claim
	validation := rs.policy.ValidateRecallForClaim(recallData)

	if !validation.Valid {
		return validation, nil
	}

	// If validation passed and we have an integrity token, write the recall bit
	if integrityToken != "" && rs.policy.EnableDeviceRecall {
		writeRequest := rs.policy.BuildRecallWriteRequest(recallData, true)

		writeResponse, err := rs.client.WriteRecallBits(ctx, integrityToken, writeRequest)
		if err != nil {
			// Log error but don't fail the claim - recall is best effort
			// In production, you might want to log this to monitoring
			return validation, fmt.Errorf("failed to write recall bits (claim still valid): %w", err)
		}

		if !writeResponse.Success {
			// Log warning but don't fail the claim
			validation.Reason = "recall_write_failed"
		}
	}

	return validation, nil
}

// ResetDeviceRecall resets a device's recall bits (for admin/forgiveness)
func (rs *RecallService) ResetDeviceRecall(ctx context.Context, integrityToken string, recallData *DeviceRecallData, resetClaimedReward bool) (*RecallWriteResponse, error) {
	if !rs.policy.EnableDeviceRecall {
		return &RecallWriteResponse{
			Success: false,
			Error:   "device_recall_disabled",
			Message: "Device recall is not enabled",
		}, nil
	}

	// Build reset request
	resetRequest := &RecallWriteRequest{
		BitFirst:  recallData.Bits.BitFirst,
		BitSecond: recallData.Bits.BitSecond,
		BitThird:  recallData.Bits.BitThird,
	}

	// Reset the claimed reward bit if requested
	if resetClaimedReward {
		switch rs.policy.ClaimedRewardBit {
		case 1:
			resetRequest.BitFirst = false
		case 2:
			resetRequest.BitSecond = false
		case 3:
			resetRequest.BitThird = false
		}
	}

	return rs.client.WriteRecallBits(ctx, integrityToken, resetRequest)
}
