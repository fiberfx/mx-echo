// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

// Package ratemem provides an in-memory token bucket per identifier for
// MX Echo's rate limiter middleware.
package ratemem

import (
	"container/list"
	"math"
	"strconv"
	"sync"
	"time"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
	"golang.org/x/time/rate"
)

var (
	_ middleware.RateLimiterStore        = (*Store)(nil)
	_ middleware.RateLimiterStoreContext = (*Store)(nil)
)

// Store keeps one token bucket for each visitor in this process.
type Store struct {
	visitors    map[string]*Visitor
	mutex       sync.Mutex
	rate        float64
	burst       int
	expiresIn   time.Duration
	lastCleanup time.Time

	maxVisitors int
	order       *list.List // the identifiers, the one seen last first; nil without a MaxVisitors

	timeNow func() time.Time
}

// Visitor tracks an identifier's token bucket and last request time.
type Visitor struct {
	*rate.Limiter
	lastSeen time.Time
	place    *list.Element // in Store.order, nil without a MaxVisitors
}

// New allows rateLimit requests per second per identifier.
// The burst defaults to the rate rounded up, with a minimum of one request.
func New(rateLimit float64) (store *Store) {
	return NewWithConfig(Config{
		Rate: rateLimit,
	})
}

// NewWithConfig creates a store with the given rate,
// burst and expiry. All identifiers share one lock for map access and cleanup.
func NewWithConfig(config Config) (store *Store) {
	store = &Store{}

	store.rate = config.Rate
	store.burst = config.Burst
	store.expiresIn = config.ExpiresIn
	if config.ExpiresIn <= 0 {
		store.expiresIn = DefaultConfig.ExpiresIn
	}
	if config.Burst == 0 {
		store.burst = int(math.Max(1, math.Ceil(float64(config.Rate))))
	}
	if config.MaxVisitors > 0 {
		store.maxVisitors = config.MaxVisitors
		store.order = list.New()
	}
	store.visitors = make(map[string]*Visitor)
	store.timeNow = time.Now
	store.lastCleanup = store.timeNow()
	return
}

// Config configures a [Store].
type Config struct {
	// Rate is the number of requests allowed per second per identifier.
	Rate float64
	// Burst is the bucket capacity. Zero uses the rate rounded up, with a minimum of one.
	Burst int
	// ExpiresIn is the idle time after which a visitor can be removed on cleanup.
	// Zero or negative uses [DefaultConfig].ExpiresIn.
	ExpiresIn time.Duration
	// MaxVisitors is how many visitors are remembered at most, so that a client that keeps changing its identifier
	// cannot fill the memory. When a new one comes and the store is full, the one seen longest ago is forgotten: should
	// it come back, it has a full bucket. Choose more than the clients you expect within ExpiresIn: a client with more
	// identifiers than MaxVisitors that takes them in turn meets no limit at all. It counts visitors and not bytes, so
	// an extractor of your own should return a short identifier.
	// Zero or negative sets no limit.
	MaxVisitors int
}

// DefaultConfig supplies the default visitor expiry.
var DefaultConfig = Config{
	ExpiresIn: 3 * time.Minute,
}

// Allow reports whether the identifier can consume one token.
func (store *Store) Allow(identifier string) (bool, error) {
	_, allowed := store.allow(identifier)
	return allowed, nil
}

// AllowContext checks the request and sets X-RateLimit-Limit and X-RateLimit-Remaining.
// When denied, it also sets Retry-After if the caller must wait for a token.
func (store *Store) AllowContext(c *echo.Context, identifier string) (bool, error) {
	limiter, allowed := store.allow(identifier)
	store.setRateLimitHeaders(c, limiter, allowed)
	return allowed, nil
}

func (store *Store) allow(identifier string) (*rate.Limiter, bool) {
	store.mutex.Lock()
	defer store.mutex.Unlock()

	limiter, exists := store.visitors[identifier]
	if !exists {
		limiter = new(Visitor)
		limiter.Limiter = rate.NewLimiter(rate.Limit(store.rate), store.burst)
		if store.order != nil {
			if len(store.visitors) >= store.maxVisitors {
				store.forget(store.order.Back().Value.(string))
			}
			limiter.place = store.order.PushFront(identifier)
		}
		store.visitors[identifier] = limiter
	} else if limiter.place != nil {
		store.order.MoveToFront(limiter.place)
	}
	now := store.timeNow()
	limiter.lastSeen = now
	if now.Sub(store.lastCleanup) > store.expiresIn {
		store.cleanupStaleVisitors(now)
	}
	return limiter.Limiter, limiter.AllowN(now, 1)
}

func (store *Store) setRateLimitHeaders(c *echo.Context, limiter *rate.Limiter, allowed bool) {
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
func (store *Store) cleanupStaleVisitors(now time.Time) {
	for id, visitor := range store.visitors {
		if now.Sub(visitor.lastSeen) > store.expiresIn {
			store.forget(id)
		}
	}
	store.lastCleanup = now
}

// forget removes a visitor. The caller holds the mutex.
func (store *Store) forget(identifier string) {
	if place := store.visitors[identifier].place; place != nil {
		store.order.Remove(place)
	}
	delete(store.visitors, identifier)
}
