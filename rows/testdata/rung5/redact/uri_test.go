// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// This probe runs only in a disposable copy of MX Code.
package routing

import (
	"crypto/rand"
	"testing"
)

func TestRung5Query(t *testing.T) {
	got := redactRequestURI("/api/v4/user?access_token=" + rand.Text() + "&page=2")
	if got != "/api/v4/user?access_token=REDACTED&page=2" {
		t.Fatal("query mask mismatch")
	}
}

func TestRung5Manifest(t *testing.T) {
	got := redactRequestURI("/api/v3/app-manifests/" + rand.Text() + "/conversions?page=2")
	if got != "/api/v3/app-manifests/{code}/conversions?page=2" {
		t.Fatal("manifest mask mismatch")
	}
}
