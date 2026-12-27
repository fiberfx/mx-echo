// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// Package service holds what a small HTTP service repeats around its routes: one start, one stop and one exit
// status, the rules of a service that listens on this machine only, and one way to read and answer JSON.
//
// It composes packages server, observe/stdhttp, fibervisor and outcome, and names no Echo type: the handler is any
// http.Handler, an *echo.Echo included. It is opt-in. The root package does not import it, and a service that needs
// another composition uses those packages directly, as examples/reference does.
//
//	func main() {
//		ctx, cancel := service.Signals()
//		defer cancel()
//		mux := http.NewServeMux()
//		mux.Handle("GET /api/healthz", service.HandlerFunc(health))
//		os.Exit(service.Config{Address: "127.0.0.1:8080"}.Run(ctx, service.HostGuard(mux)))
//	}
package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"code.jonnify.com/mx-echo/v7/fibervisor"
	"code.jonnify.com/mx-echo/v7/observe"
	"code.jonnify.com/mx-echo/v7/observe/stdhttp"
	"code.jonnify.com/mx-echo/v7/server"
)

// The exit statuses Run returns: the one report a supervisor reads. They are those of server.StopReport.ExitCode.
const (
	ExitDrained = 0 // a stop was asked for, and every request and the work ended within the drain
	ExitFailed  = 1 // the service could not serve, stopped serving without being asked, or its work failed
	ExitForced  = 2 // a stop was asked for, and the drain ended with a request or the work still running
)

// Signals returns a context that ends on the signals fv stops a service with, SIGTERM and an interrupt, and the
// function that gives the signals back their default effect.
func Signals() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), fibervisor.StopSignals()...)
}

// Config says how Run serves a handler. Address is the one field a service has to set.
type Config struct {
	// Address is the host:port to listen on. Run refuses an empty one, which would listen on a free port of every
	// interface, and judges nothing else of it: LoopbackPort does.
	Address string

	// GracefulTimeout is how long a stop waits for running requests and for Work. When fv states its stop grace, the
	// wait is shortened so that it ends 500 ms before fv's kill (fibervisor.Supervision.DrainFor). 0 or less leaves
	// the choice to the service: all of that time under fv, and 10 s otherwise.
	GracefulTimeout time.Duration

	// Work, when set, runs beside the server: a worker loop, a poller. It starts once the address is bound, so a
	// service whose port is taken never runs it. Its context ends when the stop begins, while running requests still
	// drain, and the stop waits for it within the drain.
	//
	// When Work returns nil the service goes on serving. When it returns an error before a stop was asked for, the
	// service drains and Run returns ExitFailed, since a service whose work is dead must not look healthy to its
	// supervisor. An error it returns after the stop began is logged and does not change the exit status.
	Work func(ctx context.Context) error

	// BeforeServeFunc, when set, is called with the server just before it serves, to set limits and timeouts. The
	// default is that of package server: requests are read within 30 s and answers have no limit.
	BeforeServeFunc func(s *http.Server) error

	// Logger receives the service's own log. Nil writes JSON lines to Stdout.
	Logger *slog.Logger

	// Stdout receives the bound address as one line, when the service accepts connections. Nil is os.Stdout.
	Stdout io.Writer
	// Stderr receives one JSON line per finished request, and nothing else. Nil is the call channel when fv gave the
	// process one (fibervisor.Supervision.Calls), so that fv records each request, and os.Stderr otherwise.
	Stderr io.Writer
}

// Run serves h until ctx ends, or until Work fails, and returns the exit status.
//
// It names and observes each request, with fv's attempt when fv holds the process. It reads the supervision once,
// before the first request.
func (c Config) Run(ctx context.Context, h http.Handler) int {
	sup, _ := fibervisor.Read()
	stdout, stderr := c.Stdout, c.Stderr
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
		if calls, ok := sup.Calls(); ok {
			stderr = calls
		}
	}
	logger := c.Logger
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(stdout, nil))
	}
	if c.Address == "" {
		logger.Error("the service could not serve", "error", "Config.Address is empty: want host:port")
		return ExitFailed
	}
	ctx, end := context.WithCancel(ctx)
	defer end()

	failed := make(chan error, 1) // holds Work's error when it ended the service
	var owner server.Owner
	work := func(ctx context.Context) {
		err := c.Work(ctx)
		switch {
		case err == nil:
		case ctx.Err() == nil:
			logger.Error("the work failed", "error", err.Error())
			failed <- err
			end()
		case !errors.Is(err, context.Canceled):
			logger.Error("the work ended with an error after the stop began", "error", err.Error())
		}
	}

	var stop server.StopReport
	err := server.StartConfig{
		Address:         c.Address,
		Logger:          logger,
		HideBanner:      true,
		HidePort:        true,
		GracefulTimeout: sup.DrainFor(max(c.GracefulTimeout, 0)),
		Owner:           &owner,
		OnStop:          func(report server.StopReport) { stop = report },
		// The address is the service's word that it accepts connections, so it is written once the listener is bound.
		ListenerAddrFunc: func(bound net.Addr) { fmt.Fprintln(stdout, bound.String()) },
		BeforeServeFunc: func(s *http.Server) error {
			if c.BeforeServeFunc != nil {
				if err := c.BeforeServeFunc(s); err != nil {
					return err
				}
			}
			if c.Work != nil {
				owner.Go(work)
			}
			return nil
		},
	}.Start(ctx, stdhttp.Wrap(h, observe.Observer{
		Sink:    fibervisor.LinesOf(stderr, sup),
		Attempt: sup.Path,
		Build:   fibervisor.Build(),
	}))
	if err != nil {
		logger.Error("the service could not serve", "error", err.Error())
	}
	if stop.Abandoned > 0 {
		logger.Error("the work was still running when the drain ended")
	}
	if err == nil {
		select {
		case err = <-failed:
		default:
		}
	}
	return stop.ExitCode(err)
}
