// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

// This probe runs only in a disposable copy of MX Code.
package webhook

import (
	"crypto/rand"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"code.jonnify.com/models/unittest"
	webhookmodel "code.jonnify.com/models/webhook"
)

func TestRung5DeliveryHistory(t *testing.T) {
	if unittest.PrepareTestDatabase() != nil {
		t.Fatal("fixture setup failed")
	}
	for _, tc := range []struct{ scheme, masked string }{
		{"Bearer ", "Bearer ******"},
		{"Basic ", "Basic ******"},
		{"Pages ", "Pages ******"},
		{"Other ", "******"},
	} {
		checkHistory(t, tc.scheme, tc.masked)
	}
}

func checkHistory(t *testing.T, scheme, masked string) {
	t.Helper()
	ctx := t.Context()
	token, credential := rand.Text(), rand.Text()
	authorization := scheme + credential
	type receipt struct {
		ok   bool
		body string
	}
	wire := make(chan receipt, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		wire <- receipt{
			ok: err == nil && len(body) > 0 && r.Method == http.MethodPost &&
				r.Header.Get("Authorization") == authorization &&
				r.Header.Get("X-Gitlab-Token") == token,
			body: string(body),
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	hook := gitlabTestHook(t, token, "")
	hook.URL = server.URL + "/hook"
	if webhookmodel.CreateWebhook(ctx, hook, authorization) != nil || hook.ID == 0 {
		t.Fatal("hook creation failed")
	}
	task := gitlabPushTask(t, pushTestPayload())
	task.HookID = hook.ID
	task, err := webhookmodel.CreateHookTask(ctx, task)
	if err != nil || task == nil || task.ID == 0 || task.PayloadVersion != 2 {
		t.Fatal("task creation failed")
	}
	if Deliver(ctx, task) != nil || !task.IsSucceed {
		t.Fatal("delivery failed")
	}
	var received receipt
	select {
	case received = <-wire:
		if !received.ok {
			t.Fatal("wire mismatch")
		}
	default:
		t.Fatal("no loopback request")
	}

	saved, err := webhookmodel.GetHookTaskByID(ctx, task.ID)
	if err != nil || saved == nil || saved.HookID != hook.ID {
		t.Fatal("reload failed")
	}
	if !saved.IsSucceed || saved.RequestInfo == nil || saved.RequestContent == "" {
		t.Fatal("history update missing")
	}
	history := saved.RequestInfo
	if history.URL != hook.URL || history.Body != received.body {
		t.Fatal("history URL or body changed")
	}
	if history.Headers["X-Gitlab-Token"] != "******" {
		t.Fatal("history GitLab mask mismatch")
	}
	if history.Headers["Authorization"] != masked {
		t.Fatal("history authorization mask mismatch")
	}
	for _, serialized := range []string{saved.RequestContent, saved.ResponseContent} {
		if strings.Contains(serialized, credential) || strings.Contains(serialized, token) {
			t.Fatal("serialized history disclosed a sentinel")
		}
	}
}
