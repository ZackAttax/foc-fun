package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strings"
)

// DeviceFingerprintData represents the data used to generate a device fingerprint
type DeviceFingerprintData struct {
	UserAgent    string `json:"user_agent"`
	AcceptLang   string `json:"accept_language"`
	AcceptEnc    string `json:"accept_encoding"`
	Connection   string `json:"connection"`
	Upgrade      string `json:"upgrade"`
	SecWebSocket string `json:"sec_websocket_key"`
	IPAddress    string `json:"ip_address"`
}

// GenerateDeviceFingerprint creates a device fingerprint from HTTP headers and IP
func GenerateDeviceFingerprint(r *http.Request) (string, error) {
	// Extract IP address
	ip := getClientIP(r)

	// Extract relevant headers
	fingerprintData := DeviceFingerprintData{
		UserAgent:    r.Header.Get("User-Agent"),
		AcceptLang:   r.Header.Get("Accept-Language"),
		AcceptEnc:    r.Header.Get("Accept-Encoding"),
		Connection:   r.Header.Get("Connection"),
		Upgrade:      r.Header.Get("Upgrade"),
		SecWebSocket: r.Header.Get("Sec-WebSocket-Key"),
		IPAddress:    ip,
	}

	// Create a normalized string for hashing
	normalized := normalizeFingerprintData(fingerprintData)

	// Generate SHA256 hash
	hash := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(hash[:]), nil
}

// getClientIP extracts the client IP address from the request
func getClientIP(r *http.Request) string {
	// Check for forwarded headers first
	if xForwardedFor := r.Header.Get("X-Forwarded-For"); xForwardedFor != "" {
		// X-Forwarded-For can contain multiple IPs, take the first one
		ips := strings.Split(xForwardedFor, ",")
		if len(ips) > 0 {
			return strings.TrimSpace(ips[0])
		}
	}

	if xRealIP := r.Header.Get("X-Real-IP"); xRealIP != "" {
		return xRealIP
	}

	// Fall back to RemoteAddr
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

// normalizeFingerprintData creates a normalized string from fingerprint data
func normalizeFingerprintData(data DeviceFingerprintData) string {
	// Normalize User-Agent (remove version numbers for better fingerprinting)
	userAgent := normalizeUserAgent(data.UserAgent)

	// Create a consistent string representation
	parts := []string{
		"ua:" + userAgent,
		"al:" + data.AcceptLang,
		"ae:" + data.AcceptEnc,
		"cn:" + data.Connection,
		"up:" + data.Upgrade,
		"sw:" + data.SecWebSocket,
		"ip:" + data.IPAddress,
	}

	return strings.Join(parts, "|")
}

// normalizeUserAgent normalizes the User-Agent string for better fingerprinting
func normalizeUserAgent(userAgent string) string {
	if userAgent == "" {
		return "unknown"
	}

	// Convert to lowercase and remove extra spaces
	normalized := strings.ToLower(strings.TrimSpace(userAgent))

	// Remove version numbers to make fingerprint more stable
	// This is a simple approach - in production you might want more sophisticated normalization
	normalized = strings.ReplaceAll(normalized, "mozilla/5.0", "mozilla")
	normalized = strings.ReplaceAll(normalized, "webkit/537.36", "webkit")
	normalized = strings.ReplaceAll(normalized, "chrome/", "chrome")
	normalized = strings.ReplaceAll(normalized, "safari/", "safari")
	normalized = strings.ReplaceAll(normalized, "firefox/", "firefox")
	normalized = strings.ReplaceAll(normalized, "edge/", "edge")

	return normalized
}

// ValidateFingerprint checks if a fingerprint is valid
func ValidateFingerprint(fingerprint string) error {
	if fingerprint == "" {
		return fmt.Errorf("fingerprint cannot be empty")
	}

	// Check if it's a valid hex string (SHA256 produces 64 hex characters)
	if len(fingerprint) != 64 {
		return fmt.Errorf("invalid fingerprint length: expected 64 characters, got %d", len(fingerprint))
	}

	// Check if it contains only valid hex characters
	for _, char := range fingerprint {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')) {
			return fmt.Errorf("invalid fingerprint: contains non-hex characters")
		}
	}

	return nil
}
