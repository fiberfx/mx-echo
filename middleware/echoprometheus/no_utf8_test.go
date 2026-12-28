// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echoprometheus

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Over HTTP/2 a client can send a host and a method that are no UTF-8. That must neither change the answer nor hide the
// request from the metrics.
func TestLabelsThatAreNoUTF8(t *testing.T) {
	registry := prometheus.NewRegistry()
	e := echo.New()
	e.Use(NewMiddlewareWithConfig(MiddlewareConfig{Registerer: registry, LabelFuncs: map[string]LabelValueFunc{
		"client": func(c *echo.Context, _ error) string { return c.Request().Header.Get("X-Client") },
	}}))
	e.GET("/deny", func(*echo.Context) error { return echo.ErrUnauthorized })
	for name, change := range map[string]func(*http.Request){
		"host":   func(r *http.Request) { r.Host = "x\xff.example" },
		"label":  func(r *http.Request) { r.Header.Set("X-Client", "\xff") },
		"method": func(r *http.Request) { r.Method = "G\xffT" },
	} {
		req := httptest.NewRequest(http.MethodGet, "/deny", nil)
		change(req)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		want := http.StatusUnauthorized
		if name == "method" {
			want = http.StatusMethodNotAllowed
		}
		assert.Equal(t, want, rec.Code, name)
	}
	families, err := registry.Gather()
	require.NoError(t, err)
	var counted float64
	for _, family := range families {
		if strings.HasSuffix(family.GetName(), "requests_total") {
			for _, m := range family.GetMetric() {
				counted += m.GetCounter().GetValue()
			}
		}
	}
	assert.Equal(t, float64(3), counted)
}

// The transport may read a body on after the answer; the next push must not write into it.
func TestPushesShareNoBuffer(t *testing.T) {
	registry := prometheus.NewRegistry()
	gauge := prometheus.NewGauge(prometheus.GaugeOpts{Name: "push"})
	registry.MustRegister(gauge)
	var bodies []io.Reader
	stop := io.EOF
	err := RunPushGatewayGatherer(t.Context(), PushGatewayConfig{
		PushGatewayURL: "http://gateway.invalid/metrics/job/test", PushInterval: 1, Gatherer: registry,
		ClientTransport: roundTrip(func(r *http.Request) (*http.Response, error) {
			bodies = append(bodies, r.Body)
			gauge.Inc()
			return &http.Response{StatusCode: http.StatusServiceUnavailable, Request: r, Body: http.NoBody}, nil
		}),
		ErrorHandler: func(error) error {
			if len(bodies) == 2 {
				return stop
			}
			return nil
		},
	})
	assert.ErrorIs(t, err, stop)
	first, err := io.ReadAll(bodies[0])
	require.NoError(t, err)
	assert.Contains(t, string(first), "\npush 0\n")
}
