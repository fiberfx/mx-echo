// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echootel

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestServerNameWithoutHostIsRefused(t *testing.T) {
	for _, name := range []string{":8080", "example.com:port"} {
		mw, err := Config{ServerName: name}.ToMiddleware()
		assert.Error(t, err, name)
		assert.Nil(t, mw, name)
	}
	_, err := Config{ServerName: "example.com:8080"}.ToMiddleware()
	assert.NoError(t, err)
}
