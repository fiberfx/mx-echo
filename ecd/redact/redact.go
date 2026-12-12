// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Package redact projects classified fields for storage and verifies stored
// HMACs against retained keys. It does not parse requests or sanitize logs.
package redact

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"regexp"
	"unicode/utf8"
)

// Class identifies a field's sensitivity. The zero value is invalid.
type Class int

// These classes select the default storage mode and the HMAC digest length.
const (
	Public           Class = iota + 1 // Raw by default.
	Identifier                        // Raw by default.
	SensitiveIP                       // Full HMAC by default.
	SensitiveDigest8                  // Eight hex digits by default. Collisions are possible.
)

// The names are part of the stored digest format.
var classes = [...]struct {
	name string
	mode Mode
}{
	Public:           {"Public", Raw},
	Identifier:       {"Identifier", Raw},
	SensitiveIP:      {"SensitiveIP", HMAC},
	SensitiveDigest8: {"SensitiveDigest8", HMAC},
}

func (c Class) valid() bool { return c > 0 && c < Class(len(classes)) }

// Mode controls what survives projection. Zero selects the class default.
type Mode int

// These modes determine which parts of a value are retained in storage.
const (
	Raw  Mode = iota + 1 // Keep the text unchanged.
	Mask                 // Keep no text.
	HMAC                 // Keep a keyed digest and the key ID.
)

// StorePolicy overrides storage modes by class. AllowMaskFallback converts
// effective HMAC modes to Mask if no keys are available.
type StorePolicy struct {
	Modes             map[Class]Mode
	AllowMaskFallback bool
}

// Key holds a stable key ID and 32 to 64 bytes of secret material.
type Key struct {
	ID       string
	Material []byte
}

// Keyring is an immutable snapshot. The first key projects new values.
// All keys remain available to verify earlier projections by ID.
type Keyring struct {
	keys []Key
}

var (
	keyIDPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,63}$`)
	tenantPattern = regexp.MustCompile(`^[A-Za-z0-9._:-]{0,128}$`)
)

// NewKeyring copies one to eight keys with unique lowercase IDs.
func NewKeyring(keys []Key) (*Keyring, error) {
	if len(keys) < 1 || len(keys) > 8 {
		return nil, &ConfigError{"keys", "want 1 to 8 keys"}
	}
	ring := &Keyring{keys: make([]Key, len(keys))}
	seen := make(map[string]bool, len(keys))
	for i, key := range keys {
		if !keyIDPattern.MatchString(key.ID) {
			return nil, &ConfigError{"keys.id", "invalid key ID"}
		}
		if seen[key.ID] {
			return nil, &ConfigError{"keys.id", "duplicate key ID"}
		}
		if len(key.Material) < 32 || len(key.Material) > 64 {
			return nil, &ConfigError{"keys.material", "want 32 to 64 bytes"}
		}
		seen[key.ID] = true
		ring.keys[i] = Key{ID: key.ID, Material: bytes.Clone(key.Material)}
	}
	return ring, nil
}

// Value is a single classified field, before projection.
type Value struct {
	Class Class
	Text  string
}

// Stored is a projected field. Only HMAC records carry a KeyID.
type Stored struct {
	Class Class
	Mode  Mode
	KeyID string
	Text  string
}

// ConfigError names the rejected field without including its contents.
type ConfigError struct {
	Field  string
	Reason string
}

func (e *ConfigError) Error() string { return "redact: " + e.Field + ": " + e.Reason }

// StoreProjector holds a resolved storage policy and a snapshot of its keys.
// Construct one with NewStoreProjector. It is safe for concurrent use.
type StoreProjector struct {
	modes map[Class]Mode
	keys  []Key
}

// NewStoreProjector copies the policy and requires keys for every effective
// HMAC mode unless the caller explicitly permits masking instead.
func NewStoreProjector(policy StorePolicy, ring *Keyring) (*StoreProjector, error) {
	modes := make(map[Class]Mode, len(classes)-1)
	for c, m := range policy.Modes {
		if !c.valid() {
			return nil, &ConfigError{"modes.class", "unknown class"}
		}
		if m < 0 || m > HMAC {
			return nil, &ConfigError{"modes.mode", "unknown mode"}
		}
		modes[c] = m
	}
	p := &StoreProjector{modes: modes}
	if ring != nil {
		p.keys = ring.keys
	}
	for c := Public; c < Class(len(classes)); c++ {
		if modes[c] == 0 {
			modes[c] = classes[c].mode
		}
		if modes[c] == HMAC && len(p.keys) == 0 {
			if !policy.AllowMaskFallback {
				return nil, &ConfigError{"keys", "HMAC requires a keyring"}
			}
			modes[c] = Mask
		}
	}
	return p, nil
}

func (p *StoreProjector) validate(value Value, tenant, context string) error {
	switch {
	case p == nil || p.modes == nil:
		return &ConfigError{"projector", "uninitialized"}
	case !value.Class.valid():
		return &ConfigError{"value.class", "unknown class"}
	case len(value.Text) > 4096 || !utf8.ValidString(value.Text):
		return &ConfigError{"value.text", "want valid UTF-8 of at most 4096 bytes"}
	case len(context) < 1 || len(context) > 128:
		return &ConfigError{"context", "want 1 to 128 bytes"}
	case !tenantPattern.MatchString(tenant):
		return &ConfigError{"tenant", "invalid tenant scope"}
	}
	return nil
}

// Store projects value within a tenant (empty for none) and a required
// context label. Preserve both scope arguments for future calls to Matches.
func (p *StoreProjector) Store(value Value, tenant, context string) (Stored, error) {
	if err := p.validate(value, tenant, context); err != nil {
		return Stored{}, err
	}
	s := Stored{Class: value.Class, Mode: p.modes[value.Class]}
	switch s.Mode {
	case Raw:
		s.Text = value.Text
	case HMAC:
		s.KeyID = p.keys[0].ID
		s.Text = digest(p.keys[0], value, tenant, context)
	}
	return s, nil
}

// Matches verifies an HMAC record using its original key ID, even if the
// current storage policy has changed. A well-formed mismatch returns false,
// nil. A short digest can collide and does not establish a unique identity.
func (p *StoreProjector) Matches(stored Stored, value Value, tenant, context string) (bool, error) {
	if err := p.validate(value, tenant, context); err != nil {
		return false, err
	}
	if stored.Class != value.Class {
		return false, &ConfigError{"stored.class", "class mismatch"}
	}
	if stored.Mode != HMAC {
		return false, &ConfigError{"stored.mode", "want HMAC"}
	}
	if !validDigest(stored.Class, stored.Text) {
		return false, &ConfigError{"stored.text", "invalid lowercase hex digest"}
	}
	for _, key := range p.keys {
		if key.ID == stored.KeyID {
			want := digest(key, value, tenant, context)
			return hmac.Equal([]byte(stored.Text), []byte(want)), nil
		}
	}
	return false, &ConfigError{"stored.keyID", "no matching key"}
}

func digestSize(c Class) int {
	if c == SensitiveDigest8 {
		return 8
	}
	return sha256.Size * 2
}

func validDigest(c Class, s string) bool {
	if len(s) != digestSize(c) {
		return false
	}
	for _, ch := range s {
		if ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f' {
			continue
		}
		return false
	}
	return true
}

func digest(key Key, value Value, tenant, context string) string {
	mac := hmac.New(sha256.New, key.Material)
	// Frame every field, including an empty tenant, with its byte length.
	var size [4]byte
	for _, field := range []string{"ecd-redact-v1", context, tenant, classes[value.Class].name, value.Text} {
		binary.BigEndian.PutUint32(size[:], uint32(len(field)))
		mac.Write(size[:])
		mac.Write([]byte(field))
	}
	return hex.EncodeToString(mac.Sum(nil))[:digestSize(value.Class)]
}
