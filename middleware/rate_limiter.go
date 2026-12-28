// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package middleware

import (
	"errors"
	"net/http"
	"net/netip"

	"code.jonnify.com/mx-echo/v7"
)

// Rate limit response headers set by stores that implement RateLimiterStoreContext.
const (
	HeaderXRateLimitLimit     = "X-RateLimit-Limit"
	HeaderXRateLimitRemaining = "X-RateLimit-Remaining"
)

// RateLimiterStore is the interface to be implemented by custom stores.
type RateLimiterStore interface {
	Allow(identifier string) (bool, error)
}

// RateLimiterStoreContext is an optional interface a RateLimiterStore may implement.
// When the configured store implements it, the rate limiter calls AllowContext
// (with the request context) instead of Allow, allowing the store to set response
// headers such as Retry-After or X-RateLimit-* on the allow/deny decision.
type RateLimiterStoreContext interface {
	AllowContext(c *echo.Context, identifier string) (bool, error)
}

// RateLimiterConfig defines the configuration for the rate limiter
type RateLimiterConfig struct {
	Skipper    Skipper
	BeforeFunc BeforeFunc
	// IdentifierExtractor uses *echo.Context to extract the identifier for a visitor
	IdentifierExtractor Extractor
	// Store defines a store for the rate limiter
	Store RateLimiterStore
	// ErrorHandler provides a handler to be called when IdentifierExtractor returns an error
	ErrorHandler func(c *echo.Context, err error) error
	// DenyHandler provides a handler to be called when RateLimiter denies access
	DenyHandler func(c *echo.Context, identifier string, err error) error
}

// Extractor is used to extract data from *echo.Context
type Extractor func(c *echo.Context) (string, error)

// IdentifyByNetwork is an [Extractor] that names a client by its network, from [echo.Context.RealIP]: an IPv4 address as
// it is, and an IPv6 address by its /64. One IPv6 host usually holds a whole /64, so with its address alone it has a new
// identifier, and a new limit, for each request. An IPv4 address that a translator wrote into 64:ff9b::/96 (RFC 6052) is
// that IPv4 address again. All IPv6 link-local addresses are one client.
func IdentifyByNetwork(c *echo.Context) (string, error) {
	ip := c.RealIP()
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return ip, nil // no address, as from an IPExtractor that names clients in its own way
	}
	if translated.Contains(addr) {
		b := addr.As16()
		addr = netip.AddrFrom4([4]byte(b[12:]))
	}
	if addr = addr.Unmap(); addr.Is4() {
		return addr.String(), nil
	}
	return netip.PrefixFrom(addr, 64).Masked().String(), nil
}

var translated = netip.MustParsePrefix("64:ff9b::/96")

// ErrRateLimitExceeded denotes an error raised when rate limit is exceeded
var ErrRateLimitExceeded = echo.NewHTTPError(http.StatusTooManyRequests, "rate limit exceeded")

// ErrExtractorError denotes an error raised when extractor function is unsuccessful
var ErrExtractorError = echo.NewHTTPError(http.StatusForbidden, "error while extracting identifier")

// DefaultRateLimiterConfig defines default values for RateLimiterConfig
var DefaultRateLimiterConfig = RateLimiterConfig{
	Skipper: DefaultSkipper,
	IdentifierExtractor: func(ctx *echo.Context) (string, error) {
		id := ctx.RealIP()
		return id, nil
	},
	ErrorHandler: func(c *echo.Context, err error) error {
		return ErrExtractorError.Wrap(err)
	},
	DenyHandler: func(c *echo.Context, identifier string, err error) error {
		return ErrRateLimitExceeded.Wrap(err)
	},
}

// RateLimiter limits requests by client IP using store. Stores that implement
// [RateLimiterStoreContext] can also set rate limit headers on the response.
// For an in-memory store, see code.jonnify.com/mx-echo/middleware/ratemem/v7.
func RateLimiter(store RateLimiterStore) echo.MiddlewareFunc {
	config := DefaultRateLimiterConfig
	config.Store = store

	return RateLimiterWithConfig(config)
}

// RateLimiterWithConfig limits requests using the configured store, identifier
// extractor and handlers. It panics if config.Store is nil.
func RateLimiterWithConfig(config RateLimiterConfig) echo.MiddlewareFunc {
	return toMiddlewareOrPanic(config)
}

// ToMiddleware converts RateLimiterConfig to middleware or returns an error for invalid configuration
func (config RateLimiterConfig) ToMiddleware() (echo.MiddlewareFunc, error) {
	if config.Skipper == nil {
		config.Skipper = DefaultRateLimiterConfig.Skipper
	}
	if config.IdentifierExtractor == nil {
		config.IdentifierExtractor = DefaultRateLimiterConfig.IdentifierExtractor
	}
	if config.ErrorHandler == nil {
		config.ErrorHandler = DefaultRateLimiterConfig.ErrorHandler
	}
	if config.DenyHandler == nil {
		config.DenyHandler = DefaultRateLimiterConfig.DenyHandler
	}
	if config.Store == nil {
		return nil, errors.New("echo rate limiter store configuration must be provided")
	}
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if config.Skipper(c) {
				return next(c)
			}
			if config.BeforeFunc != nil {
				config.BeforeFunc(c)
			}

			identifier, err := config.IdentifierExtractor(c)
			if err != nil {
				return config.ErrorHandler(c, err)
			}

			var allow bool
			var allowErr error
			if sc, ok := config.Store.(RateLimiterStoreContext); ok {
				allow, allowErr = sc.AllowContext(c, identifier)
			} else {
				allow, allowErr = config.Store.Allow(identifier)
			}
			if !allow {
				return config.DenyHandler(c, identifier, allowErr)
			}
			return next(c)
		}
	}, nil
}
