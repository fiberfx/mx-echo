// SPDX-License-Identifier: MIT

//go:build unix

package fibervisor

import "syscall"

// takePipe reports whether fd is an open pipe that this process may write to, and then marks it to be closed in a
// child it starts. It changes nothing about a descriptor that is not one.
//
// The write end matters: a process that inherited the number and not the descriptor may have a pipe of its own there.
// On macOS the runtime opens one for a program that listens for signals, and its read end takes the lowest number.
func takePipe(fd int) bool {
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil || uint32(st.Mode)&syscall.S_IFMT != syscall.S_IFIFO {
		return false
	}
	if _, err := syscall.Write(fd, nil); err != nil { // writes nothing, and is refused where a write would be
		return false
	}
	syscall.CloseOnExec(fd)
	return true
}
