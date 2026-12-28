// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package problem_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"code.jonnify.com/mx-echo/v7/ecd/problem"
)

// want is the expected catalogue row of one code.
type want struct {
	code, typ, title, titleJA string
	status                    int
}

const (
	echoType = "https://code.jonnify.com/mx-echo/problems/"
	ianaType = "https://iana.org/assignments/http-problem-types#"
)

// wants is the whole catalogue, written out independently of the package.
var wants = []want{
	{"admin_action_id_reused", echoType + "admin-action-id-reused", "Conflict", "競合が発生しました", 409},
	{"admin_audit_unavailable", echoType + "admin-audit-unavailable", "Service Unavailable", "サービスを利用できません", 503},
	{"admin_backend_unavailable", echoType + "admin-backend-unavailable", "Service Unavailable", "サービスを利用できません", 503},
	{"admin_busy", echoType + "admin-busy", "Service Unavailable", "サービスを利用できません", 503},
	{"admin_confirmation_required", echoType + "admin-confirmation-required", "Unprocessable Entity", "処理できないリクエストです", 422},
	{"admin_cross_origin", echoType + "admin-cross-origin", "Forbidden", "アクセスが拒否されました", 403},
	{"admin_csrf_invalid", echoType + "admin-csrf-invalid", "Forbidden", "アクセスが拒否されました", 403},
	{"admin_forbidden", echoType + "admin-forbidden", "Forbidden", "アクセスが拒否されました", 403},
	{"admin_in_progress", echoType + "admin-in-progress", "Conflict", "競合が発生しました", 409},
	{"admin_internal", echoType + "admin-internal", "Internal Server Error", "内部サーバーエラー", 500},
	{"admin_invalid_request", echoType + "admin-invalid-request", "Bad Request", "不正なリクエスト", 400},
	{"admin_method_not_allowed", echoType + "admin-method-not-allowed", "Method Not Allowed", "許可されていないメソッドです", 405},
	{"admin_not_found", echoType + "admin-not-found", "Not Found", "見つかりません", 404},
	{"admin_not_ready", echoType + "admin-not-ready", "Service Unavailable", "サービスを利用できません", 503},
	{"admin_rate_limited", echoType + "admin-rate-limited", "Too Many Requests", "リクエストが多すぎます", 429},
	{"admin_reason_required", echoType + "admin-reason-required", "Unprocessable Entity", "処理できないリクエストです", 422},
	{"admin_selection_required", echoType + "admin-selection-required", "Bad Request", "不正なリクエスト", 400},
	{"admin_timeout", echoType + "admin-timeout", "Gateway Timeout", "ゲートウェイタイムアウト", 504},
	{"admin_unauthenticated", echoType + "admin-unauthenticated", "Unauthorized", "認証が必要です", 401},
	{"binding_failed", echoType + "binding-failed", "Bad Request", "不正なリクエスト", 400},
	{"body_too_large", echoType + "body-too-large", "Request Entity Too Large", "リクエストが大きすぎます", 413},
	{"cost_exceeds_limit", echoType + "cost-exceeds-limit", "Request cost exceeds the plan's limit", "リクエストのコストがプランの上限を超えています", 403},
	{"credit_conflict", echoType + "credit-conflict", "Credit ID was already used with a different amount", "このクレジットIDは別の金額で使用済みです", 409},
	{"execution_capacity", echoType + "execution-capacity", "Service Unavailable", "サービスを利用できません", 503},
	{"execution_unavailable", echoType + "execution-unavailable", "Service Unavailable", "サービスを利用できません", 503},
	{"forbidden", echoType + "forbidden", "Forbidden", "アクセスが拒否されました", 403},
	{"idempotency_key_invalid", echoType + "idempotency-key-invalid", "Bad Request", "不正なリクエスト", 400},
	{"idempotency_key_missing", echoType + "idempotency-key-missing", "Bad Request", "不正なリクエスト", 400},
	{"idempotency_key_reused", echoType + "idempotency-key-reused", "Unprocessable Entity", "処理できないリクエストです", 422},
	{"idempotency_request_invalid", echoType + "idempotency-request-invalid", "Bad Request", "不正なリクエスト", 400},
	{"insufficient_credits", echoType + "insufficient-credits", "Request cannot be satisfied as prepaid credits are insufficient", "前払いクレジットが不足しているため処理できません", 402},
	{"invalid_request", echoType + "invalid-request", "Invalid quota administration request", "不正なクォータ管理リクエスト", 400},
	{"operation_abandoned", echoType + "operation-abandoned", "Conflict", "競合が発生しました", 409},
	{"operation_disputed", echoType + "operation-disputed", "Conflict", "競合が発生しました", 409},
	{"operation_in_progress", echoType + "operation-in-progress", "Conflict", "競合が発生しました", 409},
	{"operation_not_applied", echoType + "operation-not-applied", "Conflict", "競合が発生しました", 409},
	{"operation_policy_changed", echoType + "operation-policy-changed", "Conflict", "競合が発生しました", 409},
	{"operation_response_too_large", echoType + "operation-response-too-large", "Internal Server Error", "内部サーバーエラー", 500},
	{"operation_result_expired", echoType + "operation-result-expired", "Conflict", "競合が発生しました", 409},
	{"operation_result_unavailable", echoType + "operation-result-unavailable", "Conflict", "競合が発生しました", 409},
	{"operation_uncertain", echoType + "operation-uncertain", "Conflict", "競合が発生しました", 409},
	{"quota_exceeded", ianaType + "quota-exceeded", "Request cannot be satisfied as assigned quota has been exceeded", "割り当てられたクォータを超えたため処理できません", 429},
	{"temporary_reduced_capacity", ianaType + "temporary-reduced-capacity", "Service Unavailable", "サービスを利用できません", 503},
	{"unauthenticated", echoType + "unauthenticated", "Unauthorized", "認証が必要です", 401},
	{"unsupported_media_type", echoType + "unsupported-media-type", "Unsupported Media Type", "サポートされていないメディアタイプです", 415},
	{"validation_failed", echoType + "validation-failed", "Bad Request", "不正なリクエスト", 400},
}

func TestLookup(t *testing.T) {
	if len(wants) != 46 {
		t.Fatalf("table has %d rows, want 46", len(wants))
	}
	for _, w := range wants {
		got, ok := problem.Lookup(w.code)
		if !ok {
			t.Errorf("%s: not found", w.code)
			continue
		}
		exp := problem.Details{Type: w.typ, Title: w.title, TitleJA: w.titleJA, Status: w.status, Code: w.code}
		if !reflect.DeepEqual(got, exp) {
			t.Errorf("%s: got %+v, want %+v", w.code, got, exp)
		}
		if got.TitleJA == "" {
			t.Errorf("%s: empty TitleJA", w.code)
		}
	}
	if d, _ := problem.Lookup("idempotency_request_invalid"); d.Status != 400 {
		t.Errorf("idempotency_request_invalid: status %d, want 400", d.Status)
	}
	if d, ok := problem.Lookup("no_such_code"); ok || !reflect.DeepEqual(d, problem.Details{}) {
		t.Errorf("unknown code: got %+v, %v", d, ok)
	}
	first, _ := problem.Lookup("forbidden")
	first.Extensions = map[string]any{"x": 1}
	first.Title = "changed"
	first.Status = 1
	again, _ := problem.Lookup("forbidden")
	if again.Extensions != nil || again.Title != "Forbidden" || again.Status != 403 {
		t.Errorf("catalogue altered through a returned value: %+v", again)
	}
}

func TestNewErrorApplicationCodes(t *testing.T) {
	long := strings.Repeat("あ", 85) + "a" // 256 bytes
	if len(long) != 256 {
		t.Fatalf("test detail has %d bytes", len(long))
	}
	codes := []string{"binding_failed", "body_too_large", "forbidden", "unauthenticated", "unsupported_media_type", "validation_failed"}
	for _, code := range codes {
		for _, detail := range []string{"", long} {
			e, err := problem.NewError(code, detail)
			if err != nil || e == nil {
				t.Fatalf("%s: NewError(%d bytes) = %v, %v", code, len(detail), e, err)
			}
			exp, _ := problem.Lookup(code)
			exp.Detail = detail
			if got := e.Problem(); !reflect.DeepEqual(got, exp) {
				t.Errorf("%s: Problem() = %+v, want %+v", code, got, exp)
			}
			if !strings.Contains(e.Error(), code) {
				t.Errorf("%s: Error() = %q lacks the code", code, e.Error())
			}
		}
	}
	e, _ := problem.NewError("binding_failed", "bad json")
	if e.Error() != "problem: binding_failed: bad json" {
		t.Errorf("Error() = %q", e.Error())
	}
	e, _ = problem.NewError("binding_failed", "")
	if e.Error() != "problem: binding_failed" {
		t.Errorf("Error() = %q", e.Error())
	}
}

func TestNewErrorRefusals(t *testing.T) {
	cases := []struct {
		name, code, detail, field string
	}{
		{"catalogue code", "operation_in_progress", "", "code"},
		{"unknown code", "no_such_code", "", "code"},
		{"detail too long", "forbidden", strings.Repeat("a", 257), "detail"},
		{"detail not UTF-8", "forbidden", "\xff", "detail"},
	}
	for _, c := range cases {
		e, err := problem.NewError(c.code, c.detail)
		if e != nil {
			t.Errorf("%s: *Error = %v, want nil", c.name, e)
		}
		var ce *problem.ConfigError
		if !errors.As(err, &ce) {
			t.Errorf("%s: err = %v, want *ConfigError", c.name, err)
			continue
		}
		if ce.Field != c.field {
			t.Errorf("%s: Field = %q, want %q", c.name, ce.Field, c.field)
		}
		if exp := "problem: " + ce.Field + ": " + ce.Reason; err.Error() != exp {
			t.Errorf("%s: Error() = %q, want %q", c.name, err.Error(), exp)
		}
	}
}

// orderRejected is an application problem under the application's own type
// and code.
type orderRejected struct{}

func (orderRejected) Problem() problem.Details {
	return problem.Details{
		Type:   "https://shop.example/problems/order-rejected",
		Title:  "Order rejected",
		Status: 422,
		Code:   "order_rejected",
	}
}

// ownForbidden uses a built-in code under the application's own type.
type ownForbidden struct{}

func (ownForbidden) Problem() problem.Details {
	return problem.Details{
		Type:   "https://shop.example/problems/no-entry",
		Title:  "No entry",
		Status: 403,
		Code:   "forbidden",
	}
}

func TestOwnTypes(t *testing.T) {
	type ecdProblem interface{ Problem() problem.Details }
	for _, p := range []ecdProblem{orderRejected{}, ownForbidden{}} {
		d := p.Problem()
		if !strings.HasPrefix(d.Type, "https://shop.example/") || d.Code == "" {
			t.Errorf("%T: %+v", p, d)
		}
	}
	if (orderRejected{}).Problem().Code != "order_rejected" || (ownForbidden{}).Problem().Code != "forbidden" {
		t.Error("own codes not kept")
	}
	if _, ok := problem.Lookup("order_rejected"); ok {
		t.Error("application code leaked into the catalogue")
	}
}
