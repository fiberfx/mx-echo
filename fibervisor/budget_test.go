// SPDX-License-Identifier: MIT

package fibervisor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"code.jonnify.com/mx-echo/v7/observe"
	"code.jonnify.com/mx-echo/v7/observe/stdhttp"
	"code.jonnify.com/mx-echo/v7/reqid"
)

func TestCallLimit(t *testing.T) {
	native := 512
	if runtime.GOOS == "linux" {
		native = 4096
	}
	for _, s := range []string{"", "0", "-1", " 12", "12 ", "+12", "12x", "0x10", "4097", "18446744073709551616"} {
		if got := callLimit(s); got != native {
			t.Errorf("limit %q gave %d, want the native %d", s, got, native)
		}
	}
	for _, n := range []int{1, 481, 511, 512, 513, 4096} {
		if got := callLimit(fmt.Sprint(n)); got != min(n, native) {
			t.Errorf("limit %d gave %d, want %d", n, got, min(n, native))
		}
	}
}

// Keep the write boundaries. Only the sink serializes access.
type callWrites []string

func (w *callWrites) Write(p []byte) (int, error) {
	*w = append(*w, string(p))
	return len(p), nil
}

func TestPlainCallWrites(t *testing.T) {
	for _, limit := range []int{512, 4096} {
		var writes callWrites
		sink := Lines(&callWriter{w: &writes, limit: limit})
		for i, size := range []int{limit - 1, limit, limit + 1} {
			o := observe.Observation{ID: reqid.New(2, uint32(i)), Method: "GET", Pattern: "/路/\"\\", Attempt: "q123/run/a1", Build: "v1"}
			o.Build += strings.Repeat("x", size-1-len(o.AppendJSON(nil)))
			sink.Observe(o)
			want := string(o.AppendJSON(nil)) + "\n"
			if size > limit {
				want = strings.Replace(want, `,"attempt":"q123/run/a1"`, "", 1)
			}
			if len(writes) != i+1 || writes[i] != want {
				t.Fatalf("limit %d, size %d: want one whole call %q, got %q", limit, size, want, writes)
			}
		}
	}
}

func TestConcurrentCallWrites(t *testing.T) {
	const count = 64
	const route = "POST /api/jobs/{id}/reprocess"
	const trace = "4bf92f3577b34da6a3ce929d0e0e4736"
	cors := [2]string{"mxe_cor_23obzcbapvupu2272222", "3cl_cor_2n2oahe7u2222kn2226o"}
	s := Supervision{Trace: trace, Path: "q00000000000100000007/run/a1"}
	s.AttemptNode = nodeID(trace, s.Path)
	mux := http.NewServeMux()
	mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Err() != nil {
			w.WriteHeader(202)
			return
		}
		panic("failed")
	})
	for _, limit := range []int{512, 4096} {
		var writes callWrites
		sink := LinesOf(&callWriter{w: &writes, limit: limit}, s)
		var wg sync.WaitGroup
		for i := range count {
			wg.Go(func() {
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				if i%2 == 0 {
					cancel()
				}
				r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/api/jobs/42/reprocess", nil)
				r.Header.Set("Traceparent", fmt.Sprintf("00-%s-%016x-01", trace, i+1))
				r.Header.Set("X-Correlation-ID", cors[i%2])
				h := stdhttp.Wrap(mux, observe.Observer{
					Sink: sink, Attempt: s.Path, Build: strings.Repeat("x", limit),
					Mint: func() reqid.ID { return reqid.New(int64(i+1), 7) },
				})
				defer func() {
					if p := recover(); (i%2 == 0 && p != nil) || (i%2 != 0 && p != "failed") {
						t.Errorf("request %d panic: %v", i, p)
					}
				}()
				h.ServeHTTP(httptest.NewRecorder(), r)
			})
		}
		wg.Wait()
		if len(writes) != count {
			t.Fatalf("limit %d: %d writes for %d requests", limit, len(writes), count)
		}
		seen := map[string]bool{}
		for _, raw := range writes {
			var line struct {
				ID, Link, Cor, Method, Pattern, Admission, Kind string
				Status                                          int
				Committed, Panicked                             bool
				Start                                           int64  `json:"start_ms"`
				Duration                                        *int64 `json:"dur_us"`
			}
			if len(raw) > limit || strings.Count(raw, "\n") != 1 || !strings.HasSuffix(raw, "\n") || json.Unmarshal([]byte(raw), &line) != nil {
				t.Fatalf("invalid write at limit %d: %q", limit, raw)
			}
			id, ok := reqid.Parse(line.ID)
			i := int(id.UnixMilli()) - 1
			if !ok || i < 0 || i >= count || id != reqid.New(int64(i+1), 7) || seen[line.ID] {
				t.Fatalf("bad or repeated request: %s", raw)
			}
			seen[line.ID] = true
			kind, status := "lost-contact", 202
			if i%2 != 0 {
				kind, status = "worker-failure", 200
			}
			if line.Link != fmt.Sprintf("00-%s-%016x-01", trace, i+1) || line.Cor != cors[i%2] ||
				line.Method != "POST" || line.Pattern != route || line.Admission != "routed" ||
				line.Kind != kind || line.Status != status || line.Panicked != (i%2 != 0) || line.Committed != (i%2 == 0) ||
				line.Start <= 0 || line.Duration == nil {
				t.Errorf("request %d changed at limit %d: %s", i, limit, raw)
			}
		}
	}
}

// A service may buffer its lines. Neither a flush of many nor a line above the limit may stop the lines after it: fv drops
// that one line itself.
func TestBufferAroundTheCallChannel(t *testing.T) {
	const limit, count = 512, 100
	var got bytes.Buffer
	buffered := bufio.NewWriter(&callWriter{w: &got, limit: limit})
	sink := Lines(buffered)
	for i := range count {
		o := observe.Observation{ID: reqid.New(3, uint32(i)), Method: "GET", Pattern: "/"}
		if i == 10 {
			o.Build = strings.Repeat("x", limit)
		}
		sink.Observe(o)
	}
	if err := buffered.Flush(); err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(got.Bytes(), []byte("\n")); n != count {
		t.Errorf("%d lines arrived, want %d", n, count)
	}
}

// One request's dropped line must not hold up the others while nobody reads standard error.
func TestDroppedCallMessageHoldsNoLock(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stderr := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = stderr }()
	var got bytes.Buffer
	sink := Lines(&callWriter{w: &got, limit: 512})
	stop := make(chan struct{})
	var drops sync.WaitGroup
	drops.Go(func() { // fills the pipe, then blocks in it
		for {
			select {
			case <-stop:
				return
			default:
				sink.Observe(observe.Observation{ID: reqid.New(4, 1), Method: strings.Repeat("X", 600)})
			}
		}
	})
	time.Sleep(200 * time.Millisecond)
	done := make(chan struct{})
	go func() {
		sink.Observe(observe.Observation{ID: reqid.New(4, 2), Method: "GET"})
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Error("the line waited behind standard error")
	}
	close(stop)
	go func() { _, _ = io.Copy(io.Discard, r) }()
	drops.Wait()
	<-done
	w.Close()
}
