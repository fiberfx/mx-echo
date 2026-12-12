// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package redact_test

import (
	"bytes"
	"encoding/hex"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7/ecd/redact"
)

const (
	scope    = "webhook.replay"
	tenant   = "acme"
	ip       = "192.0.2.17"
	actor    = "operator@example.invalid"
	ipDigest = "100dda3f5cbfc17fb3958151db396fc90b35d7dec3ee5004e7e44a5ec9d37cb3"
)

func firstKey() redact.Key {
	material := make([]byte, 32)
	for i := range material {
		material[i] = byte(i)
	}
	return redact.Key{ID: "v1", Material: material}
}

func keyring(t *testing.T, keys ...redact.Key) *redact.Keyring {
	t.Helper()
	r, err := redact.NewKeyring(keys)
	if err != nil || r == nil {
		t.Fatal("valid keyring refused")
	}
	return r
}

func projector(t *testing.T, policy redact.StorePolicy, ring *redact.Keyring) *redact.StoreProjector {
	t.Helper()
	p, err := redact.NewStoreProjector(policy, ring)
	if err != nil || p == nil {
		t.Fatal("valid policy refused")
	}
	return p
}

func store(t *testing.T, p *redact.StoreProjector, c redact.Class, text string) redact.Stored {
	t.Helper()
	s, err := p.Store(redact.Value{Class: c, Text: text}, tenant, scope)
	if err != nil || s.Class != c {
		t.Fatal("valid projection refused or class changed")
	}
	return s
}

func refused(t *testing.T, err error, field string, private ...string) {
	t.Helper()
	e, ok := err.(*redact.ConfigError)
	if !ok || e == nil || e.Field != field || e.Reason == "" ||
		!strings.Contains(e.Error(), field) || !strings.Contains(e.Error(), e.Reason) {
		t.Fatalf("want ConfigError naming %s and a reason", field)
	}
	for _, s := range private {
		if s != "" && (strings.Contains(e.Error(), s) || strings.Contains(e.Error(), hex.EncodeToString([]byte(s)))) {
			t.Fatal("error disclosed input")
		}
	}
}

// These answers were computed outside Go using Python hmac.digest and
// struct.pack(">I", len(field_bytes)) for each UTF-8 field, even empty ones.
func TestStoreVectors(t *testing.T) {
	r := keyring(t, firstKey())
	p := projector(t, redact.StorePolicy{}, r)
	if store(t, p, redact.Public, "delivered") != (redact.Stored{Class: redact.Public, Mode: redact.Raw, Text: "delivered"}) ||
		store(t, p, redact.Identifier, "hook-42") != (redact.Stored{Class: redact.Identifier, Mode: redact.Raw, Text: "hook-42"}) {
		t.Fatal("default raw fields changed")
	}
	for _, tc := range []struct {
		class                       redact.Class
		text, tenant, context, want string
	}{
		{redact.SensitiveIP, ip, tenant, scope, ipDigest},
		{redact.SensitiveDigest8, actor, tenant, scope, "5afd563c"},
		{redact.SensitiveIP, ip, "", scope, "03ac887c42288bc851658bdc5fbf94a102a597bd219329600bcab67a8b484957"},
		{redact.SensitiveDigest8, actor, "", scope, "c6676fd3"},
		// Concatenating context and tenant without framing gives "cab" twice.
		{redact.SensitiveIP, "界é", "ab", "c", "e5a5753e746bdd74b095e3dbb82fc03c2b3b457cda54c2f527686b7d0c3cf4c5"},
		{redact.SensitiveIP, "界é", "b", "ca", "102858291fae577da76ca4e36ba765fc6dca991037a826c6ca11d3e15989864a"},
		{redact.SensitiveIP, "界é", "a", "分", "12f33622e437d023d124b1d6000adabac2b8c9a10ed64f9aa99069a770aa05a4"},
		{redact.SensitiveIP, "", "", "x", "5d990711f70bca4cf9b1d6b21b8bda522a52598ce1fb28b380895adceb8e43d6"},
	} {
		value := redact.Value{Class: tc.class, Text: tc.text}
		got, err := p.Store(value, tc.tenant, tc.context)
		want := redact.Stored{Class: tc.class, Mode: redact.HMAC, KeyID: "v1", Text: tc.want}
		if err != nil || got != want {
			t.Fatal("framed vector mismatch")
		}
		if ok, err := p.Matches(want, value, tc.tenant, tc.context); err != nil || !ok {
			t.Fatal("known digest did not verify")
		}
	}
	override := projector(t, redact.StorePolicy{Modes: map[redact.Class]redact.Mode{
		redact.Identifier: redact.HMAC, redact.Public: redact.HMAC,
	}}, r)
	for _, tc := range []struct {
		class      redact.Class
		text, want string
	}{
		{redact.Identifier, "hook-42", "0e97947e093fcbcdf5198fa288fc741603ecca00aa3a467698983a774e2a1f41"},
		{redact.Public, "delivered", "808f817efd70c71d9d7dbbeac167de709579945052f0933349409f7b815eb054"},
	} {
		s := store(t, override, tc.class, tc.text)
		if s.Mode != redact.HMAC || s.KeyID != "v1" || s.Text != tc.want {
			t.Fatal("explicit HMAC mismatch")
		}
		if ok, err := p.Matches(s, redact.Value{Class: tc.class, Text: tc.text}, tenant, scope); err != nil || !ok {
			t.Fatal("current policy prevented verification")
		}
	}
}

func TestMaskFallback(t *testing.T) {
	for _, ring := range []*redact.Keyring{nil, {}} {
		p, err := redact.NewStoreProjector(redact.StorePolicy{}, ring)
		if p != nil {
			t.Fatal("default policy allowed absent keys")
		}
		refused(t, err, "keys")
		fallback := redact.StorePolicy{AllowMaskFallback: true}
		p = projector(t, fallback, ring)
		for _, c := range []redact.Class{redact.SensitiveIP, redact.SensitiveDigest8} {
			if store(t, p, c, actor) != (redact.Stored{Class: c, Mode: redact.Mask}) {
				t.Fatal("fallback retained text or key")
			}
		}
		for _, c := range []redact.Class{redact.Public, redact.Identifier} {
			if store(t, p, c, "hook-42") != (redact.Stored{Class: c, Mode: redact.Raw, Text: "hook-42"}) {
				t.Fatal("fallback changed raw default")
			}
		}
		s := redact.Stored{Class: redact.SensitiveIP, Mode: redact.HMAC, KeyID: "v1", Text: ipDigest}
		ok, err := p.Matches(s, redact.Value{Class: s.Class, Text: ip}, tenant, scope)
		if ok {
			t.Fatal("verified without keys")
		}
		refused(t, err, "stored.keyID", ip, s.Text)
	}
	modes := map[redact.Class]redact.Mode{redact.SensitiveIP: redact.Raw, redact.SensitiveDigest8: redact.Mask}
	p := projector(t, redact.StorePolicy{Modes: modes}, nil)
	if store(t, p, redact.SensitiveIP, ip).Text != ip || store(t, p, redact.SensitiveDigest8, actor) != (redact.Stored{Class: redact.SensitiveDigest8, Mode: redact.Mask}) {
		t.Fatal("keyless explicit policy mismatch")
	}
	modes[redact.Identifier] = redact.HMAC
	p, err := redact.NewStoreProjector(redact.StorePolicy{Modes: modes}, nil)
	if p != nil {
		t.Fatal("explicit HMAC allowed absent keys")
	}
	refused(t, err, "keys")
	policy := redact.StorePolicy{Modes: modes, AllowMaskFallback: true}
	p = projector(t, policy, nil)
	if store(t, p, redact.Identifier, actor) != (redact.Stored{Class: redact.Identifier, Mode: redact.Mask}) ||
		store(t, p, redact.SensitiveIP, ip).Text != ip {
		t.Fatal("fallback ignored overrides")
	}
	p = projector(t, policy, keyring(t, firstKey()))
	if store(t, p, redact.Identifier, actor).Mode != redact.HMAC {
		t.Fatal("masked despite available key")
	}
}

func TestPolicySnapshot(t *testing.T) {
	modes := map[redact.Class]redact.Mode{redact.SensitiveIP: redact.Raw, redact.SensitiveDigest8: 0}
	p := projector(t, redact.StorePolicy{Modes: modes}, keyring(t, firstKey()))
	want := redact.Stored{Class: redact.SensitiveIP, Mode: redact.Raw, Text: ip}
	if store(t, p, redact.SensitiveIP, ip) != want {
		t.Fatal("raw override ignored")
	}
	modes[redact.SensitiveIP] = redact.Mask
	modes[redact.Identifier] = redact.HMAC
	if store(t, p, redact.SensitiveIP, ip) != want || store(t, p, redact.Identifier, "hook-42").Mode != redact.Raw {
		t.Fatal("caller map changed projection")
	}
	if store(t, p, redact.Public, "delivered").Mode != redact.Raw ||
		store(t, p, redact.SensitiveDigest8, actor).Text != "5afd563c" {
		t.Fatal("override changed other defaults")
	}
}

func TestKeyringBounds(t *testing.T) {
	material := bytes.Repeat([]byte{0x5a}, 64)
	keys := make([]redact.Key, 9)
	for i := range keys {
		keys[i] = redact.Key{ID: string(rune('0' + i)), Material: material}
	}
	keys[7].ID = "a._-" + strings.Repeat("z", 60)
	keyring(t, keys[:8]...)
	keyring(t, redact.Key{ID: "a", Material: material[:32]})
	for _, tc := range []struct {
		keys  []redact.Key
		field string
	}{
		{nil, "keys"},
		{keys, "keys"},
		{[]redact.Key{keys[0], keys[0]}, "keys.id"},
		{[]redact.Key{{ID: "v1", Material: material[:31]}}, "keys.material"},
		{[]redact.Key{{ID: "v1", Material: bytes.Repeat([]byte{0x5a}, 65)}}, "keys.material"},
	} {
		r, err := redact.NewKeyring(tc.keys)
		if r != nil {
			t.Fatal("invalid ring accepted")
		}
		refused(t, err, tc.field, string(material[:31]))
	}
	for _, id := range []string{"", "V1!", "V1", "-v1", "_a", ".a", "a:", "a b", "a\n", "é", strings.Repeat("a", 65)} {
		r, err := redact.NewKeyring([]redact.Key{{ID: id, Material: material}})
		if r != nil {
			t.Fatal("invalid ID accepted")
		}
		refused(t, err, "keys.id", string(material))
	}
}

func TestInputBounds(t *testing.T) {
	r := keyring(t, firstKey())
	for _, tc := range []struct {
		class redact.Class
		mode  redact.Mode
		field string
	}{
		{0, redact.Raw, "modes.class"}, {-1, redact.Raw, "modes.class"}, {5, 0, "modes.class"},
		{redact.Public, -1, "modes.mode"}, {redact.Public, 4, "modes.mode"},
	} {
		p, err := redact.NewStoreProjector(redact.StorePolicy{Modes: map[redact.Class]redact.Mode{tc.class: tc.mode}}, r)
		if p != nil {
			t.Fatal("invalid policy accepted")
		}
		refused(t, err, tc.field)
	}
	p := projector(t, redact.StorePolicy{}, r)
	v := redact.Value{Class: redact.SensitiveIP, Text: ip}
	s := store(t, p, v.Class, v.Text)
	maxText := strings.Repeat("é", 2048)
	maxContext := strings.Repeat("é", 64)
	maxTenant := strings.Repeat("aZ0._:-1", 16)
	if _, err := p.Store(redact.Value{Class: redact.Identifier, Text: maxText}, maxTenant, maxContext); err != nil {
		t.Fatal("maximum byte lengths refused")
	}
	for _, tc := range []struct {
		class                        redact.Class
		text, tenant, context, field string
	}{
		{0, ip, tenant, scope, "value.class"},
		{-1, ip, tenant, scope, "value.class"},
		{5, ip, tenant, scope, "value.class"},
		{redact.Public, actor + "\xff", tenant, scope, "value.text"},
		{redact.SensitiveIP, maxText + "a", tenant, scope, "value.text"},
		{v.Class, ip, tenant, "", "context"},
		{v.Class, ip, tenant, maxContext + "a", "context"},
		{v.Class, ip, maxTenant + "a", scope, "tenant"},
		{v.Class, ip, "bad space", scope, "tenant"},
		{v.Class, ip, "acmé", scope, "tenant"},
		{v.Class, ip, "bad/path", scope, "tenant"},
	} {
		value := redact.Value{Class: tc.class, Text: tc.text}
		got, err := p.Store(value, tc.tenant, tc.context)
		if got != (redact.Stored{}) {
			t.Fatal("partial result on invalid input")
		}
		refused(t, err, tc.field, tc.text, tc.tenant, tc.context)
		ok, err := p.Matches(s, value, tc.tenant, tc.context)
		if ok {
			t.Fatal("invalid input matched")
		}
		refused(t, err, tc.field, tc.text, s.Text)
	}
	for _, zero := range []*redact.StoreProjector{nil, {}} {
		got, err := zero.Store(v, tenant, scope)
		if got != (redact.Stored{}) {
			t.Fatal("zero projector produced stored data")
		}
		refused(t, err, "projector", v.Text)
		ok, err := zero.Matches(s, v, tenant, scope)
		if ok {
			t.Fatal("zero projector matched")
		}
		refused(t, err, "projector", v.Text, s.Text)
	}
}

func TestRotation(t *testing.T) {
	keys := []redact.Key{firstKey()}
	r := keyring(t, keys...)
	p := projector(t, redact.StorePolicy{}, r)
	v := redact.Value{Class: redact.SensitiveIP, Text: ip}
	old := store(t, p, v.Class, v.Text)
	keys[0].Material[0]++
	if store(t, p, v.Class, v.Text) != old {
		t.Fatal("caller bytes changed projection")
	}
	next := redact.Key{ID: "v2", Material: bytes.Repeat([]byte{0xa5}, 64)}
	keys[0] = next
	if store(t, p, v.Class, v.Text) != old {
		t.Fatal("caller slice changed projection")
	}
	p = projector(t, redact.StorePolicy{}, keyring(t, next, firstKey()))
	current := store(t, p, v.Class, v.Text)
	if old.KeyID != "v1" || current.KeyID != "v2" || current.Text == old.Text {
		t.Fatal("rotation did not change active key and digest")
	}
	if ok, err := p.Matches(old, v, tenant, scope); err != nil || !ok {
		t.Fatal("retained key did not verify")
	}
	if ok, err := p.Matches(current, v, tenant, scope); err != nil || !ok {
		t.Fatal("active key did not verify")
	}
	changed := old
	changed.Text = strings.Repeat("0", 64)
	wrongID := old
	wrongID.KeyID = current.KeyID
	for _, tc := range []struct {
		stored                redact.Stored
		text, tenant, context string
	}{
		{old, ip, "another", scope},
		{old, ip, tenant, scope + ".other"},
		{old, "192.0.2.18", tenant, scope},
		{changed, ip, tenant, scope},
		{wrongID, ip, tenant, scope},
	} {
		ok, err := p.Matches(tc.stored, redact.Value{Class: v.Class, Text: tc.text}, tc.tenant, tc.context)
		if ok || err != nil {
			t.Fatal("a valid mismatch must return false without error")
		}
	}
	// A current digest with an unknown ID must never use the active key.
	for _, id := range []string{"", "v3"} {
		bad := current
		bad.KeyID = id
		ok, err := p.Matches(bad, v, tenant, scope)
		if ok {
			t.Fatal("unknown key matched")
		}
		refused(t, err, "stored.keyID", v.Text, bad.Text, string(next.Material))
	}
}

func TestMalformedRecords(t *testing.T) {
	p := projector(t, redact.StorePolicy{}, keyring(t, firstKey()))
	for _, v := range []redact.Value{{Class: redact.SensitiveIP, Text: ip}, {Class: redact.SensitiveDigest8, Text: actor}} {
		check := func(bad redact.Stored, field string) {
			t.Helper()
			ok, err := p.Matches(bad, v, tenant, scope)
			if ok {
				t.Fatal("malformed record matched")
			}
			refused(t, err, field, v.Text, bad.Text, string(firstKey().Material))
		}
		s := store(t, p, v.Class, v.Text)
		for _, mode := range []redact.Mode{0, redact.Raw, redact.Mask, 999} {
			bad := s
			bad.Mode = mode
			check(bad, "stored.mode")
		}
		for _, c := range []redact.Class{0, redact.Identifier, 999} {
			bad := s
			bad.Class = c
			check(bad, "stored.class")
		}
		for _, text := range []string{"", s.Text[1:], s.Text + "0", strings.ToUpper(s.Text), "g" + s.Text[1:], " " + s.Text[1:]} {
			bad := s
			bad.Text = text
			check(bad, "stored.text")
		}
	}
}
