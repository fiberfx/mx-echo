// SPDX-License-Identifier: MIT

//go:build !unix

package fibervisor

// takePipe is false where fv does not run.
func takePipe(int) bool { return false }
