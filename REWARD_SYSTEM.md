# Reward Claim System

This document describes the nonce-based reward claim system implemented in the foc-fun backend.

## Overview

The reward system implements a secure, nonce-based mechanism for claiming rewards with the following features:

- **One reward per user**: Enforced at the database level with unique constraints
- **Nonce-based security**: HMAC-signed nonces with short TTL (2-5 minutes)
- **Device fingerprinting**: Rate limiting based on device characteristics
- **Device Recall integration**: Google Play Integrity Device Recall for persistent device tracking
- **Replay protection**: Nonces can only be used once

## Database Schema

### Tables Added

1. **reward_claims**: Tracks successful reward claims
   - `user_id` (unique): User identifier
   - `claimed_at`: Timestamp of claim
   - `integrity_summary`: Claim integrity data
   - `token_hash`: Hash of the claimed token

2. **nonces**: Manages nonce lifecycle
   - `nonce_id`: Unique identifier (hash of encoded nonce)
   - `issued_at`: When nonce was created
   - `expires_at`: When nonce expires
   - `status`: 'issued', 'used', or 'expired'

3. **device_fingerprints**: Device-based rate limiting
   - `fingerprint_hash`: SHA256 hash of device characteristics
   - `first_seen_at`: When device was first seen
   - `last_seen_at`: Most recent activity
   - `claim_count`: Number of claims from this device

4. **device_recall_log**: Device Recall operation tracking
   - `user_id`: User who made the claim
   - `integrity_token_hash`: Hash of the integrity token used
   - `recall_bits_before`: Recall bits before the operation
   - `recall_bits_after`: Recall bits after the operation
   - `write_success`: Whether the recall write was successful
   - `write_error`: Error message if write failed

5. **reward_claims** (updated): Now includes Device Recall data
   - `recall_bits_before`: Recall bits before claim
   - `recall_bits_after`: Recall bits after claim
   - `recall_write_success`: Whether recall write succeeded
   - `recall_write_error`: Recall write error if any

## API Endpoints

### 1. Generate Nonce
```
POST /api/rewards/generate-nonce
```

**Request:**
```json
{
  "user_id": "user123",
  "package_name": "my-package"
}
```

**Response:**
```json
{
  "nonce": "eyJkYXRhIjoi...base64url-encoded-nonce"
}
```

### 2. Claim Reward
```
POST /api/rewards/claim
```

**Request:**
```json
{
  "nonce": "eyJkYXRhIjoi...base64url-encoded-nonce",
  "user_id": "user123",
  "integrity_summary": "claim-data-summary",
  "token_hash": "sha256-hash-of-token",
  "device_fingerprint": "optional-device-fingerprint",
  "integrity_token": "play-integrity-token",
  "recall_data": {
    "bits": {
      "bitFirst": false,
      "bitSecond": false,
      "bitThird": false
    },
    "metadata": {
      "writeMonth": 12,
      "writeYear": 2024
    }
  }
}
```

**Response:**
```json
{
  "success": true,
  "message": "Reward claimed successfully"
}
```

### 3. Check Claim Status
```
GET /api/rewards/status?user_id=user123
```

**Response:**
```json
{
  "user_id": "user123",
  "claimed": false
}
```

### 4. Cleanup Expired Nonces (Admin)
```
POST /api/rewards/cleanup-nonces
```

### 5. Reset Device Recall (Admin)
```
POST /api/rewards/reset-device-recall
```

**Request:**
```json
{
  "integrity_token": "play-integrity-token",
  "recall_data": {
    "bits": {
      "bitFirst": true,
      "bitSecond": false,
      "bitThird": false
    },
    "metadata": {
      "writeMonth": 12,
      "writeYear": 2024
    }
  },
  "reset_claimed": true
}
```

**Response:**
```json
{
  "success": true,
  "message": "Device recall reset successfully"
}
```

## Configuration

The system can be configured via environment variables or config files:

- `NONCE_SECRET_KEY`: Secret key for HMAC signing (required in production)
- `NONCE_TTL_MINUTES`: Nonce time-to-live in minutes (default: 5)
- `MaxClaimsPerDevice`: Maximum claims per device per day (default: 3)
- `PLAY_INTEGRITY_PACKAGE_NAME`: Android package name for Play Integrity
- `PLAY_INTEGRITY_SERVICE_ACCOUNT_KEY`: Service account JSON for Play Integrity API
- `EnableDeviceRecall`: Enable/disable Device Recall feature (default: false)

## Security Features

### Nonce Security
- **HMAC-SHA256 signing**: Prevents tampering
- **Short TTL**: 2-5 minutes to minimize replay window
- **One-time use**: Nonces are marked as 'used' after consumption
- **Purpose validation**: Nonces are tied to "reward-claim" purpose

### Device Fingerprinting
- **Multi-factor fingerprinting**: User-Agent, headers, IP address
- **Rate limiting**: Configurable daily limits per device
- **Automatic generation**: Fingerprints generated from request headers

### Device Recall (Google Play Integrity)
- **Persistent device tracking**: Survives app reinstalls and device resets
- **3 recall bits per device**: Configurable bit assignments for different purposes
- **Server-to-server writes**: Updates recall bits via Play Integrity API
- **Privacy-preserving**: Only your app can read/write your 3 bits
- **14-day token validity**: Integrity tokens valid for up to 14 days for writes

### Database Constraints
- **Unique user claims**: One reward per user enforced at DB level
- **Nonce uniqueness**: Prevents duplicate nonce generation
- **Status tracking**: Clear lifecycle management for nonces

## Usage Flow

### Standard Flow (without Device Recall)
1. **Client requests nonce**: Send user_id and package_name to generate-nonce endpoint
2. **Server generates nonce**: Creates HMAC-signed nonce with 5-minute TTL
3. **Client claims reward**: Send nonce with claim data to claim endpoint
4. **Server validates**: Checks nonce validity, user eligibility, and device limits
5. **Reward recorded**: Successful claim stored in database

### Device Recall Flow (with Play Integrity)
1. **Client requests nonce**: Send user_id and package_name to generate-nonce endpoint
2. **Server generates nonce**: Creates HMAC-signed nonce with 5-minute TTL
3. **Client gets Play Integrity token**: Request integrity token from Play Integrity API
4. **Client claims reward**: Send nonce, integrity token, and recall data to claim endpoint
5. **Server validates recall**: Checks Device Recall bits for previous claims/abuse
6. **Server processes claim**: If valid, processes claim and writes recall bit
7. **Reward recorded**: Successful claim stored with recall data

## Error Handling

The system returns structured error responses:

```json
{
  "error": "error_code",
  "message": "Human-readable error message"
}
```

Common error codes:
- `already_claimed`: User has already claimed a reward
- `invalid_nonce`: Nonce validation failed
- `rate_limited`: Device exceeded daily claim limit
- `user_mismatch`: User ID doesn't match nonce
- `missing_fields`: Required fields not provided
- `device_already_claimed`: Device has already claimed a reward (Device Recall)
- `device_abuse_flagged`: Device has been flagged for abuse (Device Recall)
- `device_cooldown_active`: Device is in a cooldown period (Device Recall)
- `recall_processing_failed`: Device Recall processing failed

## Development Notes

- Nonces are automatically cleaned up via the cleanup endpoint
- Device fingerprints are generated automatically if not provided
- All database operations use proper context handling
- Configuration supports both YAML files and environment variables
- Device Recall is disabled by default and requires beta access from Google
- Mock client is used for development/testing when Device Recall is disabled
- Recall operations are logged for debugging and monitoring
- OAuth2 token refresh for Play Integrity API needs to be implemented for production

## Device Recall Setup

### Prerequisites
1. **Google Play Console access** with Play Integrity API enabled
2. **Beta access** to Device Recall feature (submit interest form)
3. **Service account** with Play Integrity API permissions
4. **Android app** with Play Integrity SDK integrated

### Configuration Steps
1. Enable Device Recall in Play Console: App integrity → Play Integrity API → Settings → Change responses → Device recall ON
2. Create service account and download JSON key
3. Set environment variables:
   - `PLAY_INTEGRITY_PACKAGE_NAME`: Your Android package name
   - `PLAY_INTEGRITY_SERVICE_ACCOUNT_KEY`: Service account JSON content
4. Set `EnableDeviceRecall: true` in config
5. Configure bit assignments in config (default: bit1=claimed, bit2=abuse, bit3=cooldown)

### Bit Assignment Policy
- **Bit 1 (bitFirst)**: "claimed high-value reward" - tracks if device has claimed
- **Bit 2 (bitSecond)**: "manual abuse flag" - for admin-flagged abusive devices  
- **Bit 3 (bitThird)**: "cool-down active" - for temporary cooldown periods

### Testing
- Use mock client in development (automatically enabled when Device Recall disabled)
- Test with real Play Integrity tokens in staging environment
- Monitor recall operation logs for debugging
