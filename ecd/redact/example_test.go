// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package redact_test

import (
	"crypto/rand"
	"fmt"

	"code.jonnify.com/mx-echo/v7/ecd/redact"
)

func ExampleStoreProjector_Matches() {
	// In an application load both keys from durable secret storage.
	newKey := func(id string) redact.Key {
		material := make([]byte, 32)
		rand.Read(material)
		return redact.Key{ID: id, Material: material}
	}
	projector := func(keys ...redact.Key) *redact.StoreProjector {
		ring, err := redact.NewKeyring(keys)
		if err != nil {
			panic(err)
		}
		p, err := redact.NewStoreProjector(redact.StorePolicy{}, ring)
		if err != nil {
			panic(err)
		}
		return p
	}

	v1 := newKey("v1")
	address := redact.Value{Class: redact.SensitiveIP, Text: "192.0.2.17"}
	old, err := projector(v1).Store(address, "acme", "webhook.replay")
	if err != nil {
		panic(err)
	}
	rotated := projector(newKey("v2"), v1)
	ok, err := rotated.Matches(old, address, "acme", "webhook.replay")
	if err != nil {
		panic(err)
	}
	current, err := rotated.Store(address, "acme", "webhook.replay")
	if err != nil {
		panic(err)
	}
	fmt.Println(old.KeyID, ok, current.KeyID)
	// Output: v1 true v2
}
