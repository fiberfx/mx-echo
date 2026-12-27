// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package site

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"
)

// file is what a Site remembers of a file it has read. It holds as long as the file is the same.
type file struct {
	mu     sync.Mutex
	info   fs.FileInfo // nil when nothing is remembered
	tag    string      // the content's, without quotes and without the encoding
	policy string
}

// maxKnown bounds what a Site remembers when a publish step gives its files new names again and again.
const maxKnown = 4096

// settled is how old the last change of a file must be before its tag is remembered. A file system may write two
// changes down with the same time, the coarsest of them within two seconds.
const settled = 2 * time.Second

// policed reports whether the file name is a page that [Options.Policy] makes a policy for.
func (s *Site) policed(name string) bool {
	return s.options.Policy != nil && strings.HasPrefix(ContentType(name), "text/html")
}

// remember returns the tag and the policy of the open file name, from its content the first time and whenever it has
// changed. One request reads the file, and the others that ask for it meanwhile wait for what it finds.
func (s *Site) remember(name string, f opened) (tag, policy string, err error) {
	s.mu.Lock()
	known := s.known[name]
	if known == nil {
		if len(s.known) >= maxKnown {
			for other := range s.known {
				delete(s.known, other)
				break
			}
		}
		known = &file{}
		s.known[name] = known
	}
	s.mu.Unlock()

	known.mu.Lock()
	defer known.mu.Unlock()
	if known.info != nil && s.same(known.info, f.info) {
		return known.tag, known.policy, nil
	}
	known.info = nil
	began, sum := time.Now(), sha256.New()
	if s.policed(name) {
		html, err := io.ReadAll(f)
		if err != nil {
			return "", "", err
		}
		sum.Write(html)
		policy = s.options.Policy(html)
	} else if _, err := io.Copy(sum, f); err != nil {
		return "", "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", "", err
	}
	tag = hex.EncodeToString(sum.Sum(nil)[:16])
	if began.Sub(changed(f.info)) >= settled {
		known.info, known.tag, known.policy = f.info, tag, policy
	}
	return tag, policy, nil
}

// same reports whether two looks at a name saw the same file with the same content. A size and a modification time are
// not enough: a build with fixed times repeats both, and a file system gives a new file the number of a removed one.
func (s *Site) same(a, b fs.FileInfo) bool {
	return a.Size() == b.Size() && a.ModTime().Equal(b.ModTime()) && changed(a).Equal(changed(b)) &&
		(s.fixed || os.SameFile(a, b))
}
