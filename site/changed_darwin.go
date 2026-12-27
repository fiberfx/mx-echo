// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"io/fs"
	"syscall"
	"time"
)

// changed returns when the system last saw the file change. No program can set that time, as it can the modification
// time, which is the answer for a file that is not on a disk.
func changed(info fs.FileInfo) time.Time {
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		return time.Unix(stat.Ctimespec.Unix())
	}
	return info.ModTime()
}
