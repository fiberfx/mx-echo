// SPDX-License-Identifier: MIT

package fibervisor

import (
	"io"
	"os"
	"strconv"
	"sync"
)

// fv names the descriptor of an attempt's call channel and the largest atomic write in bytes (fv's calls.rs).
const (
	callsEnv    = "FV_CALLS"
	callsMaxEnv = "FV_CALLS_MAX"
)

// Calls returns the call channel fv gave this attempt, and true; else nil and false, and the service writes its lines
// where it wrote them before. Under `fv run --calls lines`, or `calls: lines` on a service of a stack, fv records each
// line written there beside the run, and `fv calls` reads it back: a finished request is then a call of the attempt.
// Give the channel to Lines, whose line holds the key fv names a call by.
//
// It is false for the zero Supervision, without FV_CALLS, and when the descriptor FV_CALLS names is not an open pipe
// this process may write to. The last is a process that inherited fv's variables and not the descriptor: the number may
// by then be a file of its own, which Calls neither writes to nor closes. A pipe of its own whose write end took that
// number before the first call is one it cannot tell from fv's; Env and LinkEnv leave FV_CALLS out of a child's
// environment. Windows has no fv, and there it is always false.
//
// The first call decides for the process, and the channel stays open until the process ends, when fv ends the
// attempt's lines. A child started after it does not inherit the channel; one started before it does. fv takes a line of
// at most 4,096 bytes. A Write waits only while the pipe is full, as a write to standard error does, and is lost when
// fv is gone.
func (s Supervision) Calls() (io.Writer, bool) {
	if !s.held() {
		return nil, false
	}
	w := callChannel()
	return w, w != nil
}

// callChannel is the channel FV_CALLS names, or nil. The *os.File is kept for the life of the process: a second one on
// the same descriptor would close it when it is collected.
var callChannel = sync.OnceValue(func() io.Writer {
	fd, err := strconv.Atoi(os.Getenv(callsEnv))
	if err != nil || fd <= 2 || !takePipe(fd) {
		return nil
	}
	return os.NewFile(uintptr(fd), "fv-calls")
})
