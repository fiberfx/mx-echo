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
