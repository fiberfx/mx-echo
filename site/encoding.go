// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// codings are the encodings a build writes, the better one first: it wins when the client likes both the same.
var codings = [2]coding{{"br", ".br"}, {"gzip", ".gz"}}

type coding struct{ name, suffix string }

// encodedFile is an open compressed file.
type encodedFile struct {
	io.ReadSeeker
	io.Closer
	size int64
}

// encoded opens the compressed file of name that the client likes best, by the lines of its Accept-Encoding header
// (RFC 9110 §12.5.3). It returns nil when the original is the answer, and false when the client refuses that too.
func (s *Site) encoded(tree fs.FS, name string, accept []string) (*encodedFile, coding, bool) {
	quality := qualities(accept)
	identity, named := quality["identity"]
	order := codings
	if quality.of(order[1].name) > quality.of(order[0].name) {
		order[0], order[1] = order[1], order[0]
	}
	for _, c := range order {
		if q := quality.of(c.name); q <= 0 || q < identity {
			continue
		}
		f, info, ok := openFile(tree, path.Join(s.options.Encoded, name+c.suffix))
		if !ok {
			continue
		}
		if body, ok := f.(io.ReadSeeker); ok {
			return &encodedFile{body, f, info.Size()}, c, true
		}
		f.Close()
	}
	// The original is acceptable unless the client excludes it, by its name or by a "*" that no name overrides.
	star, any := quality["*"]
	return nil, coding{}, !(named && identity == 0 || !named && any && star == 0)
}

// weights are the codings of an Accept-Encoding header with their weights.
type weights map[string]float64

// of returns the weight of a coding: its own, else that of "*", else 0.
func (w weights) of(coding string) float64 {
	if q, ok := w[coding]; ok {
		return q
	}
	return w["*"]
}

// qualities reads the lines of an Accept-Encoding header. A weight that is not a number from 0 to 1 counts as 0.
func qualities(lines []string) weights {
	w := weights{}
	for _, line := range lines {
		for part := range strings.SplitSeq(line, ",") {
			coding, params, _ := strings.Cut(part, ";")
			coding = strings.ToLower(strings.TrimSpace(coding))
			if coding == "" {
				continue
			}
			q := 1.0
			for param := range strings.SplitSeq(params, ";") {
				key, value, _ := strings.Cut(param, "=")
				if !strings.EqualFold(strings.TrimSpace(key), "q") {
					continue
				}
				var err error
				if q, err = strconv.ParseFloat(strings.TrimSpace(value), 64); err != nil || !(q >= 0 && q <= 1) {
					q = 0
				}
			}
			w[coding] = q
		}
	}
	return w
}
