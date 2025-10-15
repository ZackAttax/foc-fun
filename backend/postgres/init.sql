-- TODO: Make unique on name:version
CREATE TABLE IF NOT EXISTS Classes (
  id integer PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  hash char(64) NOT NULL,
  name text NOT NULL,
  version text NOT NULL
);
CREATE INDEX IF NOT EXISTS Classes_hash ON Classes (hash);
CREATE INDEX IF NOT EXISTS Classes_name ON Classes (name);
CREATE INDEX IF NOT EXISTS Classes_version ON Classes (version);

CREATE TABLE IF NOT EXISTS RegisteredClasses (
  hash char(64) NOT NULL
);
CREATE INDEX IF NOT EXISTS RegisteredClasses_hash ON RegisteredClasses (hash);

CREATE TABLE IF NOT EXISTS Contracts (
  id integer PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  address char(64) NOT NULL,
  class_hash char(64) NOT NULL
);
CREATE INDEX IF NOT EXISTS Contracts_address ON Contracts (address);
CREATE INDEX IF NOT EXISTS Contracts_class_hash ON Contracts (class_hash);

CREATE TABLE IF NOT EXISTS RegisteredContracts (
  address char(64) NOT NULL
);
CREATE INDEX IF NOT EXISTS RegisteredContracts_address ON RegisteredContracts (address);

CREATE TABLE IF NOT EXISTS Events (
  id INTEGER PRIMARY KEY,
  contract_address char(64) NOT NULL,
  selector char(64) NOT NULL
);
CREATE INDEX IF NOT EXISTS Events_contract_address ON Events (contract_address);
CREATE INDEX IF NOT EXISTS Events_selector ON Events (selector);

CREATE TABLE IF NOT EXISTS RegisteredEvents (
  event_id INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS RegisteredEvents_event_id ON RegisteredEvents (event_id);

CREATE TABLE IF NOT EXISTS ProcessedEvents (
  id INTEGER PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  event_id INTEGER NOT NULL,
  keys text[] NOT NULL,
  data text[] NOT NULL
);
CREATE INDEX IF NOT EXISTS ProcessedEvents_event_id ON ProcessedEvents (event_id);
CREATE INDEX IF NOT EXISTS ProcessedEvents_keys ON ProcessedEvents USING GIN (keys);
CREATE INDEX IF NOT EXISTS ProcessedEvents_data ON ProcessedEvents USING GIN (data);

-- Reward Claims System Tables

-- Table for tracking reward claims (one per user)
CREATE TABLE IF NOT EXISTS reward_claims (
  id integer PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  user_id text NOT NULL UNIQUE,
  claimed_at timestamp with time zone NOT NULL DEFAULT NOW(),
  integrity_summary text NOT NULL,
  token_hash char(64) NOT NULL
);
CREATE INDEX IF NOT EXISTS reward_claims_user_id ON reward_claims (user_id);
CREATE INDEX IF NOT EXISTS reward_claims_claimed_at ON reward_claims (claimed_at);

-- Table for tracking nonces (issued -> used status)
CREATE TABLE IF NOT EXISTS nonces (
  id integer PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  nonce_id text NOT NULL UNIQUE,
  issued_at timestamp with time zone NOT NULL DEFAULT NOW(),
  expires_at timestamp with time zone NOT NULL,
  status text NOT NULL DEFAULT 'issued' CHECK (status IN ('issued', 'used', 'expired'))
);
CREATE INDEX IF NOT EXISTS nonces_nonce_id ON nonces (nonce_id);
CREATE INDEX IF NOT EXISTS nonces_status ON nonces (status);
CREATE INDEX IF NOT EXISTS nonces_expires_at ON nonces (expires_at);

-- Table for device fingerprinting and rate limiting
CREATE TABLE IF NOT EXISTS device_fingerprints (
  id integer PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  fingerprint_hash char(64) NOT NULL UNIQUE,
  first_seen_at timestamp with time zone NOT NULL DEFAULT NOW(),
  last_seen_at timestamp with time zone NOT NULL DEFAULT NOW(),
  claim_count integer NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS device_fingerprints_fingerprint_hash ON device_fingerprints (fingerprint_hash);
CREATE INDEX IF NOT EXISTS device_fingerprints_first_seen_at ON device_fingerprints (first_seen_at);
CREATE INDEX IF NOT EXISTS device_fingerprints_claim_count ON device_fingerprints (claim_count);

-- Device Recall tracking table
CREATE TABLE IF NOT EXISTS device_recall_log (
  id integer PRIMARY KEY GENERATED ALWAYS AS IDENTITY,
  user_id text NOT NULL,
  integrity_token_hash char(64) NOT NULL,
  recall_bits_before jsonb,
  recall_bits_after jsonb,
  write_success boolean NOT NULL DEFAULT false,
  write_error text,
  created_at timestamp with time zone NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS device_recall_log_user_id ON device_recall_log (user_id);
CREATE INDEX IF NOT EXISTS device_recall_log_integrity_token_hash ON device_recall_log (integrity_token_hash);
CREATE INDEX IF NOT EXISTS device_recall_log_created_at ON device_recall_log (created_at);

-- Update reward_claims to include recall information
ALTER TABLE reward_claims ADD COLUMN IF NOT EXISTS recall_bits_before jsonb;
ALTER TABLE reward_claims ADD COLUMN IF NOT EXISTS recall_bits_after jsonb;
ALTER TABLE reward_claims ADD COLUMN IF NOT EXISTS recall_write_success boolean DEFAULT false;
ALTER TABLE reward_claims ADD COLUMN IF NOT EXISTS recall_write_error text;
