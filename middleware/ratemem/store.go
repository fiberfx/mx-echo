// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

// Package ratemem provides an in-memory token bucket per identifier for
// MX Echo's rate limiter middleware.
package ratemem

import (
	"math"
	"strconv"
	"sync"
	"time"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
	"golang.org/x/time/rate"
)

var (
	_ middleware.RateLimiterStore        = (*RateLimiterMemoryStore)(nil)
	_ middleware.RateLimiterStoreContext = (*RateLimiterMemoryStore)(nil)
)

// RateLimiterMemoryStore keeps one token bucket for each visitor in this process.
type RateLimiterMemoryStore struct {
	visitors    map[string]*Visitor
	mutex       sync.Mutex
	rate        float64
	burst       int
	expiresIn   time.Duration
	lastCleanup time.Time

	timeNow func() time.Time
}

// Visitor tracks an identifier's token bucket and last request time.
type Visitor struct {
	*rate.Limiter
	lastSeen time.Time
}

// NewRateLimiterMemoryStore allows rateLimit requests per second per identifier.
// The burst defaults to the rate rounded up, with a minimum of one request.
func NewRateLimiterMemoryStore(rateLimit float64) (store *RateLimiterMemoryStore) {
	return NewRateLimiterMemoryStoreWithConfig(RateLimiterMemoryStoreConfig{
		Rate: rateLimit,
	})
}

// NewRateLimiterMemoryStoreWithConfig creates a store with the given rate,
// burst and expiry. All identifiers share one lock for map access and cleanup.
func NewRateLimiterMemoryStoreWithConfig(config RateLimiterMemoryStoreConfig) (store *RateLimiterMemoryStore) {
	store = &RateLimiterMemoryStore{}

	store.rate = config.Rate
	store.burst = config.Burst
	store.expiresIn = config.ExpiresIn
	if config.ExpiresIn <= 0 {
		store.expiresIn = DefaultRateLimiterMemoryStoreConfig.ExpiresIn
	}
	if config.Burst == 0 {
		store.burst = int(math.Max(1, math.Ceil(float64(config.Rate))))
	}
	store.visitors = make(map[string]*Visitor)
	store.timeNow = time.Now
	store.lastCleanup = store.timeNow()
	return
}

// RateLimiterMemoryStoreConfig configures a [RateLimiterMemoryStore].
type RateLimiterMemoryStoreConfig struct {
	// Rate is the number of requests allowed per second per identifier.
	Rate float64
	// Burst is the bucket capacity. Zero uses the rate rounded up, with a minimum of one.
	Burst int
	// ExpiresIn is the idle time after which a visitor can be removed on cleanup.
	// Zero or negative uses [DefaultRateLimiterMemoryStoreConfig].ExpiresIn.
	ExpiresIn time.Duration
}

// DefaultRateLimiterMemoryStoreConfig supplies the default visitor expiry.
var DefaultRateLimiterMemoryStoreConfig = RateLimiterMemoryStoreConfig{
	ExpiresIn: 3 * time.Minute,
}

// Allow reports whether the identifier can consume one token.
func (store *RateLimiterMemoryStore) Allow(identifier string) (bool, error) {
	_, allowed := store.allow(identifier)
	return allowed, nil
}

// AllowContext checks the request and sets X-RateLimit-Limit and X-RateLimit-Remaining.
// When denied, it also sets Retry-After if the caller must wait for a token.
func (store *RateLimiterMemoryStore) AllowContext(c *echo.Context, identifier string) (bool, error) {
	limiter, allowed := store.allow(identifier)
	store.setRateLimitHeaders(c, limiter, allowed)
	return allowed, nil
}

func (store *RateLimiterMemoryStore) allow(identifier string) (*rate.Limiter, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	limiter, exists := store.visitors[identifier]
	if !exists {
		limiter = new(Visitor)
		limiter.Limiter = rate.NewLimiter(rate.Limit(store.rate), store.burst)
		store.visitors[identifier] = limiter
	}
	now := store.timeNow()
	limiter.lastSeen = now
	if now.Sub(store.lastCleanup) > store.expiresIn {
		store.cleanupStaleVisitors(now)
	}
	return limiter.Limiter, limiter.AllowN(now, 1)
}

func (store *RateLimiterMemoryStore) setRateLimitHeaders(c *echo.Context, limiter *rate.Limiter, allowed bool) {
	header := c.Response().Header()
	header.Set(middleware.HeaderXRateLimitLimit, strconv.Itoa(store.burst))

	remaining := max(int(math.Floor(limiter.Tokens())), 0)
	header.Set(middleware.HeaderXRateLimitRemaining, strconv.Itoa(remaining))

	if !allowed {
		reservation := limiter.ReserveN(store.timeNow(), 1)
		if delay := reservation.Delay(); delay > 0 {
			header.Set(echo.HeaderRetryAfter, strconv.Itoa(int(math.Ceil(delay.Seconds()))))
		}
		reservation.Cancel()
	}
}

/*
cleanupStaleVisitors helps manage the size of the visitors map by removing stale records
of users who haven't visited again after the configured expiry time has elapsed
*/
func (store *RateLimiterMemoryStore) cleanupStaleVisitors(now time.Time) {
	for id, visitor := range store.visitors {
		if now.Sub(visitor.lastSeen) > store.expiresIn {
			delete(store.visitors, id)
		}
	}
	store.lastCleanup = now
}
