// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoprometheus

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A push gateway that is away must not end the service: the default handler ignores the error and the next push follows.
func TestPushGatewayAwayKeepsPushing(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var tries atomic.Int32
	err := RunPushGatewayGatherer(ctx, PushGatewayConfig{
		PushGatewayURL: "http://gateway.invalid", PushInterval: time.Millisecond, Gatherer: prometheus.NewRegistry(),
		ClientTransport: roundTrip(func(*http.Request) (*http.Response, error) {
			if tries.Add(1) == 3 {
				cancel()
			}
			return nil, errors.New("connection refused")
		}),
	})
	assert.ErrorIs(t, err, context.Canceled)
	assert.GreaterOrEqual(t, tries.Load(), int32(3))
}

type body struct {
	io.Reader
	closed *atomic.Int32
}

func (b body) Close() error { b.closed.Add(1); return nil }

func TestPushGatewayClosesEachAnswer(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var sent, closed atomic.Int32
	_ = RunPushGatewayGatherer(ctx, PushGatewayConfig{
		PushGatewayURL: "http://gateway.invalid", PushInterval: time.Millisecond, Gatherer: prometheus.NewRegistry(),
		ClientTransport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if sent.Add(1) == 3 {
				defer cancel()
			}
			status := http.StatusOK
			if sent.Load() == 2 {
				status = http.StatusBadGateway
			}
			return &http.Response{StatusCode: status, Request: r, Header: http.Header{}, Body: body{strings.NewReader("ok"), &closed}}, nil
		}),
	})
	assert.Equal(t, sent.Load(), closed.Load())
}

// A gateway that sends the status and holds the body must not stop the pushes after it.
func TestPushGatewayThatHoldsTheBodyDoesNotStopThePushes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var pushes atomic.Int32
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if pushes.Add(1) == 3 {
			cancel()
		}
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		<-r.Context().Done()
	}))
	defer gateway.Close()
	_ = RunPushGatewayGatherer(ctx, PushGatewayConfig{
		PushGatewayURL: gateway.URL, PushInterval: time.Millisecond, Gatherer: prometheus.NewRegistry(),
	})
	assert.GreaterOrEqual(t, pushes.Load(), int32(3))
}

// A gateway that takes the connection and never answers is given up, reported, and asked again.
func TestPushGatewayThatNeverAnswersIsGivenUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		var failures []error
		start := time.Now()
		err := RunPushGatewayGatherer(ctx, PushGatewayConfig{
			PushGatewayURL: "http://gateway.invalid", PushInterval: time.Second, Gatherer: prometheus.NewRegistry(),
			ClientTransport: roundTrip(func(r *http.Request) (*http.Response, error) {
				select {
				case <-r.Context().Done():
					return nil, r.Context().Err()
				case <-time.After(time.Hour):
					return nil, errors.New("no timeout")
				}
			}),
			ErrorHandler: func(err error) error {
				if failures = append(failures, err); len(failures) == 2 {
					cancel()
				}
				return nil
			},
		})
		assert.ErrorIs(t, err, context.Canceled)
		assert.Less(t, time.Since(start), time.Minute)
		assert.GreaterOrEqual(t, len(failures), 2)
		for _, failure := range failures[:2] { // one more may follow the cancel
			assert.ErrorIs(t, failure, context.DeadlineExceeded)
		}
	})
}
