// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package echo_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/middleware"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type flushFirst struct {
	flush func() error
	r     io.Reader
}

func (f *flushFirst) Read(p []byte) (int, error) {
	if f.flush != nil {
		if err := f.flush(); err != nil {
			return 0, err
		}
		f.flush = nil
	}
	return f.r.Read(p)
}

type noReader struct{}

func (noReader) Read([]byte) (int, error) { return 0, errors.New("the source is gone") }

// Server-sent events flush the header before the first event. It must have the status of the stream, once.
func TestStreamKeepsItsStatusWhenTheReaderFlushesFirst(t *testing.T) {
	for name, mw := range map[string]echo.MiddlewareFunc{
		"plain": func(next echo.HandlerFunc) echo.HandlerFunc { return next },
		"gzip":  middleware.Gzip(),
		"dump":  middleware.BodyDump(func(*echo.Context, []byte, []byte, error) {}),
	} {
		for body, r := range map[string]io.Reader{"event": strings.NewReader("data: x\n\n"), "nothing": strings.NewReader("")} {
			t.Run(name+" "+body, func(t *testing.T) {
				var log bytes.Buffer
				e := echo.New()
				e.Logger = slog.New(slog.NewTextHandler(&log, nil))
				e.Use(mw)
				e.GET("/", func(c *echo.Context) error {
					flush := http.NewResponseController(c.Response()).Flush // taken before the stream begins
					return c.Stream(http.StatusAccepted, "text/event-stream", &flushFirst{flush, r})
				})
				server := httptest.NewServer(e)
				defer server.Close()
				res, err := http.Get(server.URL)
				require.NoError(t, err)
				got, err := io.ReadAll(res.Body)
				require.NoError(t, err)
				require.NoError(t, res.Body.Close())
				assert.Equal(t, http.StatusAccepted, res.StatusCode)
				assert.Equal(t, "text/event-stream", res.Header.Get(echo.HeaderContentType))
				assert.Equal(t, body == "event", len(got) > 0)
				assert.Empty(t, log.String())
			})
		}
	}
}

// A stream that fails before it writes leaves the answer, its status and its type to the error handler.
func TestStreamThatFailsFirstLeavesTheStatus(t *testing.T) {
	e := echo.New()
	e.GET("/", func(c *echo.Context) error {
		err := c.Stream(http.StatusAccepted, "text/event-stream", noReader{})
		resp, uErr := echo.UnwrapResponse(c.Response())
		require.NoError(t, uErr)
		assert.Equal(t, http.StatusOK, resp.Status)
		return err
	})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.Equal(t, echo.MIMEApplicationJSON, rec.Header().Get(echo.HeaderContentType))
}

func TestMethodNotAllowedAfterRemoveHasThePathOfARouteThatIsThere(t *testing.T) {
	router := echo.NewRouter(echo.RouterConfig{})
	e := echo.NewWithConfig(echo.Config{Router: router})
	e.GET("/:y", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })
	e.POST("/:x", func(c *echo.Context) error { return c.NoContent(http.StatusNoContent) })
	require.NoError(t, router.Remove(http.MethodPost, "/:x"))
	var path string
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error { path = c.Path(); return next(c) }
	})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/a", nil))
	assert.Equal(t, http.StatusMethodNotAllowed, rec.Code)
	assert.Equal(t, "/:y", path)
}
