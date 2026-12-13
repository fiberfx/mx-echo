// SPDX-License-Identifier: MIT

// Command bookmarks is a read-later service on MX Echo v7.0.3: a JSON API whose bookmarks live in one owner store
// (SQLite, durability class D2) under Ecd IDs, with optimistic concurrency through ETag and If-Match, RFC 9457
// problem details for every error, and a graceful stop on SIGINT or SIGTERM.
//
//	bookmarks -addr 127.0.0.1:8080 -db bookmarks.db
//
// Standard output holds the bound address as its first line, then one JSON line per request (the RequestLogger
// middleware). The process exits 0 after a graceful stop and 1 when it cannot open the store or listen.
package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"code.jonnify.com/mx-echo/v7"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "address to listen on (port 0 picks a free one)")
	db := flag.String("db", "bookmarks.db", "the owner store file; created on first start")
	flag.Parse()
	if err := run(*addr, *db); err != nil {
		fmt.Fprintln(os.Stderr, "bookmarks:", err)
		os.Exit(1)
	}
}

func run(addr, db string) error {
	ids, err := newMinter()
	if err != nil {
		return err
	}
	store, err := OpenStore(db, ids)
	if err != nil {
		return err
	}
	defer store.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app := &App{store: store, ids: ids, now: time.Now}
	return echo.StartConfig{
		Address:          addr,
		HideBanner:       true,
		HidePort:         true,
		GracefulTimeout:  5 * time.Second,
		ListenerAddrFunc: func(a net.Addr) { fmt.Println(a.String()) },
	}.Start(ctx, app.Handler())
}
