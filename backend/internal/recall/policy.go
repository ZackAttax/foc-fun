package recall

import (
	"time"
)

// RecallBits represents the 3 recall bits from Play Integrity Device Recall
type RecallBits struct {
	BitFirst  bool `json:"bitFirst"`
	BitSecond bool `json:"bitSecond"`
	BitThird  bool `json:"bitThird"`
}

// RecallMetadata contains additional recall information
type RecallMetadata struct {
	WriteMonth int `json:"writeMonth"` // Last write month
	WriteYear  int `json:"writeYear"`  // Last write year
}

// DeviceRecallData represents the complete recall data from Play Integrity
type DeviceRecallData struct {
	Bits     RecallBits     `json:"bits"`
	Metadata RecallMetadata `json:"metadata"`
}

// RecallPolicy defines how recall bits are used for different purposes
type RecallPolicy struct {
	// Bit assignments for different purposes
	ClaimedRewardBit   int `json:"claimed_reward_bit"`    // Which bit tracks "claimed high-value reward"
	ManualAbuseFlagBit int `json:"manual_abuse_flag_bit"` // Which bit tracks "manual abuse flag"
	CoolDownActiveBit  int `json:"cooldown_active_bit"`   // Which bit tracks "cool-down active"

	// Policy settings
	EnableDeviceRecall bool `json:"enable_device_recall"` // Feature flag for Device Recall
	RequireRecallCheck bool `json:"require_recall_check"` // Whether to require recall check for claims
}

// DefaultRecallPolicy returns the default recall policy configuration
func DefaultRecallPolicy() *RecallPolicy {
	return &RecallPolicy{
		ClaimedRewardBit:   1,     // Use bitFirst for "claimed high-value reward"
		ManualAbuseFlagBit: 2,     // Use bitSecond for "manual abuse flag"
		CoolDownActiveBit:  3,     // Use bitThird for "cool-down active"
		EnableDeviceRecall: false, // Disabled by default until beta access
		RequireRecallCheck: false, // Not required until enabled
	}
}

// GetClaimedRewardBit returns the current state of the "claimed reward" bit
func (p *RecallPolicy) GetClaimedRewardBit(recallData *DeviceRecallData) bool {
	if recallData == nil {
		return false
	}

	switch p.ClaimedRewardBit {
	case 1:
		return recallData.Bits.BitFirst
	case 2:
		return recallData.Bits.BitSecond
	case 3:
		return recallData.Bits.BitThird
	default:
		return false
	}
}

// GetManualAbuseFlagBit returns the current state of the "manual abuse flag" bit
func (p *RecallPolicy) GetManualAbuseFlagBit(recallData *DeviceRecallData) bool {
	if recallData == nil {
		return false
	}

	switch p.ManualAbuseFlagBit {
	case 1:
		return recallData.Bits.BitFirst
	case 2:
		return recallData.Bits.BitSecond
	case 3:
		return recallData.Bits.BitThird
	default:
		return false
	}
}

// GetCoolDownActiveBit returns the current state of the "cool-down active" bit
func (p *RecallPolicy) GetCoolDownActiveBit(recallData *DeviceRecallData) bool {
	if recallData == nil {
		return false
	}

	switch p.CoolDownActiveBit {
	case 1:
		return recallData.Bits.BitFirst
	case 2:
		return recallData.Bits.BitSecond
	case 3:
		return recallData.Bits.BitThird
	default:
		return false
	}
}

// BuildRecallWriteRequest creates a request to write recall bits
func (p *RecallPolicy) BuildRecallWriteRequest(recallData *DeviceRecallData, newClaimedReward bool) *RecallWriteRequest {
	req := &RecallWriteRequest{
		BitFirst:  recallData.Bits.BitFirst,
		BitSecond: recallData.Bits.BitSecond,
		BitThird:  recallData.Bits.BitThird,
	}

	// Update the appropriate bit based on policy
	switch p.ClaimedRewardBit {
	case 1:
		req.BitFirst = newClaimedReward
	case 2:
		req.BitSecond = newClaimedReward
	case 3:
		req.BitThird = newClaimedReward
	}

	return req
}

// RecallWriteRequest represents a request to write recall bits
type RecallWriteRequest struct {
	BitFirst  bool `json:"bitFirst"`
	BitSecond bool `json:"bitSecond"`
	BitThird  bool `json:"bitThird"`
}

// RecallWriteResponse represents the response from the recall write API
type RecallWriteResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

// RecallValidationResult represents the result of recall validation
type RecallValidationResult struct {
	Valid           bool   `json:"valid"`
	Reason          string `json:"reason,omitempty"`
	DeviceClaimed   bool   `json:"device_claimed"`
	ManualAbuseFlag bool   `json:"manual_abuse_flag"`
	CoolDownActive  bool   `json:"cooldown_active"`
}

// ValidateRecallForClaim validates recall data for a reward claim
func (p *RecallPolicy) ValidateRecallForClaim(recallData *DeviceRecallData) *RecallValidationResult {
	result := &RecallValidationResult{
		Valid: true,
	}

	if !p.EnableDeviceRecall || recallData == nil {
		return result
	}

	// Check if device has already claimed a reward
	if p.GetClaimedRewardBit(recallData) {
		result.Valid = false
		result.Reason = "device_already_claimed"
		result.DeviceClaimed = true
		return result
	}

	// Check for manual abuse flag
	if p.GetManualAbuseFlagBit(recallData) {
		result.Valid = false
		result.Reason = "device_abuse_flagged"
		result.ManualAbuseFlag = true
		return result
	}

	// Check for cool-down period
	if p.GetCoolDownActiveBit(recallData) {
		result.Valid = false
		result.Reason = "device_cooldown_active"
		result.CoolDownActive = true
		return result
	}

	// Set the current state for reference
	result.DeviceClaimed = p.GetClaimedRewardBit(recallData)
	result.ManualAbuseFlag = p.GetManualAbuseFlagBit(recallData)
	result.CoolDownActive = p.GetCoolDownActiveBit(recallData)

	return result
}

// IsRecallDataFresh checks if recall data is recent enough to be useful
func IsRecallDataFresh(recallData *DeviceRecallData, maxAgeDays int) bool {
	if recallData == nil {
		return false
	}

	// Check if we have write metadata
	if recallData.Metadata.WriteYear == 0 || recallData.Metadata.WriteMonth == 0 {
		return false
	}

	// Calculate the write date
	writeDate := time.Date(recallData.Metadata.WriteYear, time.Month(recallData.Metadata.WriteMonth), 1, 0, 0, 0, 0, time.UTC)
	cutoffDate := time.Now().AddDate(0, 0, -maxAgeDays)

	return writeDate.After(cutoffDate)
}
