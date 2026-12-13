// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package ownerstore_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"code.jonnify.com/mx-echo/ownerstore/v7"
	"code.jonnify.com/mx-echo/v7/reqid"
)

type clock struct{}

func (clock) NowMs() uint64 { return uint64(time.Now().UnixMilli()) }

type random struct{}

func (random) Fill(b []byte) error { _, err := rand.Read(b); return err }

type pid struct{}

func (pid) Pid() uint32 { return uint32(os.Getpid()) }

// A service creates its store once, then opens it on every start. Each write names the revision it read, so a
// second writer holding an old revision meets a Conflict instead of overwriting.
func Example() {
	dir, err := os.MkdirTemp("", "ownerstore-example-")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "service.db")

	// A process with no lease from an allocator mints detached Ecd IDs.
	ids, err := reqid.NewDetached(random{}, clock{}, pid{})
	if err != nil {
		panic(err)
	}
	storeID, _ := ids.MintKind("sto")
	if err := ownerstore.Create(path, storeID, ownerstore.D2); err != nil {
		panic(err)
	}
	s, err := ownerstore.Open(path)
	if err != nil {
		panic(err)
	}
	defer s.Close()
	ctx := context.Background()

	id, _ := ids.MintKind("itm")
	res, err := s.Insert(ctx, id, []byte(`{"title":"draft"}`))
	fmt.Println(res.Outcome, res.Rev, err)

	res, err = s.Update(ctx, id, 1, []byte(`{"title":"final"}`))
	fmt.Println(res.Outcome, res.Rev, err)

	// Another writer still holding revision 1: nothing is written, and the Result carries what it met.
	res, err = s.Update(ctx, id, 1, []byte(`{"title":"stale"}`))
	fmt.Println(res.Outcome, res.Rev, errors.Is(err, ownerstore.ErrConflict), string(res.Stored))

	it, ok, _ := s.Get(ctx, id)
	fmt.Println(ok, it.Rev, string(it.Value))

	// A second owner of the same file is refused while the first holds it.
	_, err = ownerstore.Open(path)
	fmt.Println(errors.Is(err, ownerstore.ErrHeld))
	// Output:
	// committed 1 <nil>
	// committed 2 <nil>
	// conflict 2 true {"title":"final"}
	// true 2 {"title":"final"}
	// true
}
