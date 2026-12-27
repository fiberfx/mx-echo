// SPDX-License-Identifier: MIT

//go:build unix

package fibervisor

import "syscall"

// takePipe reports whether fd is an open pipe, and then marks it to be closed in a child this process starts. It
// changes nothing about a descriptor that is not one.
func takePipe(fd int) bool {
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil || uint32(st.Mode)&syscall.S_IFMT != syscall.S_IFIFO {
		return false
	}
	syscall.CloseOnExec(fd)
	return true
}
