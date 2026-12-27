// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

//go:build !linux && !darwin

package site

import (
	"io/fs"
	"time"
)

// changed returns the modification time, the only time that this system's files are asked for here.
func changed(info fs.FileInfo) time.Time { return info.ModTime() }
