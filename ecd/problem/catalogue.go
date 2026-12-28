// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package problem

import "strings"

// entry is the catalogue row of one code. The type URI is derived from the
// code by typeFor, and Lookup copies the row into a fresh Details.
type entry struct {
	Title   string
	TitleJA string
	Status  int
}

// iana names the two codes whose type is an IANA registered problem type.
var iana = map[string]string{
	"quota_exceeded":             "https://iana.org/assignments/http-problem-types#quota-exceeded",
	"temporary_reduced_capacity": "https://iana.org/assignments/http-problem-types#temporary-reduced-capacity",
}

// typeBase is where the types of ECD live. A client may compare a type, so it stays for good: it is on the host of the
// module path, which no release of MX Echo can do without. PROBLEMS.md describes each type.
const typeBase = "https://code.jonnify.com/mx-echo/problems/"

// typeFor returns the problem type URI of a catalogue code: the IANA URI for
// the two registered codes, otherwise the URI under typeBase whose last
// segment is the code with each underscore replaced by a hyphen.
func typeFor(code string) string {
	if u, ok := iana[code]; ok {
		return u
	}
	return typeBase + strings.ReplaceAll(code, "_", "-")
}

// catalogue holds the 46 built-in codes, one entry per line. English titles
// are those of the published example documents, except temporary_reduced_capacity,
// which has no example document: its English title is defined here. Every
// Japanese title is defined here; codes with one English title share one
// Japanese title.
var catalogue = map[string]entry{
	"admin_action_id_reused":       {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"admin_audit_unavailable":      {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"admin_backend_unavailable":    {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"admin_busy":                   {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"admin_confirmation_required":  {Title: "Unprocessable Entity", TitleJA: "処理できないリクエストです", Status: 422},
	"admin_cross_origin":           {Title: "Forbidden", TitleJA: "アクセスが拒否されました", Status: 403},
	"admin_csrf_invalid":           {Title: "Forbidden", TitleJA: "アクセスが拒否されました", Status: 403},
	"admin_forbidden":              {Title: "Forbidden", TitleJA: "アクセスが拒否されました", Status: 403},
	"admin_in_progress":            {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"admin_internal":               {Title: "Internal Server Error", TitleJA: "内部サーバーエラー", Status: 500},
	"admin_invalid_request":        {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
	"admin_method_not_allowed":     {Title: "Method Not Allowed", TitleJA: "許可されていないメソッドです", Status: 405},
	"admin_not_found":              {Title: "Not Found", TitleJA: "見つかりません", Status: 404},
	"admin_not_ready":              {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"admin_rate_limited":           {Title: "Too Many Requests", TitleJA: "リクエストが多すぎます", Status: 429},
	"admin_reason_required":        {Title: "Unprocessable Entity", TitleJA: "処理できないリクエストです", Status: 422},
	"admin_selection_required":     {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
	"admin_timeout":                {Title: "Gateway Timeout", TitleJA: "ゲートウェイタイムアウト", Status: 504},
	"admin_unauthenticated":        {Title: "Unauthorized", TitleJA: "認証が必要です", Status: 401},
	"binding_failed":               {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
	"body_too_large":               {Title: "Request Entity Too Large", TitleJA: "リクエストが大きすぎます", Status: 413},
	"cost_exceeds_limit":           {Title: "Request cost exceeds the plan's limit", TitleJA: "リクエストのコストがプランの上限を超えています", Status: 403},
	"credit_conflict":              {Title: "Credit ID was already used with a different amount", TitleJA: "このクレジットIDは別の金額で使用済みです", Status: 409},
	"execution_capacity":           {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"execution_unavailable":        {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"forbidden":                    {Title: "Forbidden", TitleJA: "アクセスが拒否されました", Status: 403},
	"idempotency_key_invalid":      {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
	"idempotency_key_missing":      {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
	"idempotency_key_reused":       {Title: "Unprocessable Entity", TitleJA: "処理できないリクエストです", Status: 422},
	"idempotency_request_invalid":  {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
	"insufficient_credits":         {Title: "Request cannot be satisfied as prepaid credits are insufficient", TitleJA: "前払いクレジットが不足しているため処理できません", Status: 402},
	"invalid_request":              {Title: "Invalid quota administration request", TitleJA: "不正なクォータ管理リクエスト", Status: 400},
	"operation_abandoned":          {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_disputed":           {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_in_progress":        {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_not_applied":        {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_policy_changed":     {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_response_too_large": {Title: "Internal Server Error", TitleJA: "内部サーバーエラー", Status: 500},
	"operation_result_expired":     {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_result_unavailable": {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"operation_uncertain":          {Title: "Conflict", TitleJA: "競合が発生しました", Status: 409},
	"quota_exceeded":               {Title: "Request cannot be satisfied as assigned quota has been exceeded", TitleJA: "割り当てられたクォータを超えたため処理できません", Status: 429},
	"temporary_reduced_capacity":   {Title: "Service Unavailable", TitleJA: "サービスを利用できません", Status: 503},
	"unauthenticated":              {Title: "Unauthorized", TitleJA: "認証が必要です", Status: 401},
	"unsupported_media_type":       {Title: "Unsupported Media Type", TitleJA: "サポートされていないメディアタイプです", Status: 415},
	"validation_failed":            {Title: "Bad Request", TitleJA: "不正なリクエスト", Status: 400},
}
