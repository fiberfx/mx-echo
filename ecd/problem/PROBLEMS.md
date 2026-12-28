# ECD problem types

Package `problem` gives each error an [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) `type` and a `code`. A type is `https://code.jonnify.com/mx-echo/problems/` and the name below; the two of the IANA registry are their own. Compare `type` or `code`; `title` and `detail` are for people. Up to v7.6.0 the types began with `https://echo.jonnify.com/ecd/problems/`, a host that no longer exists.

A test holds this list to the catalogue.

## admin-action-id-reused

`admin_action_id_reused`, 409 Conflict.

The console refused an action commit. The confirmation token is missing, malformed or invalid for this action and input; the receipt cache holds different input under this `action_id`; or the audit sink already has this action ID with different content.

## admin-audit-unavailable

`admin_audit_unavailable`, 503 Service Unavailable.

The console could not write the action's intent record to the audit sink, so it did not run the action. This happens when `Config.Audit` is nil and `AllowUnauditedWrites` is false, or when the sink returns an error.

## admin-backend-unavailable

`admin_backend_unavailable`, 503 Service Unavailable.

A built-in panel failed to read its quota store, execution store or Stripe export status. The response does not include the backend error.

## admin-busy

`admin_busy`, 503 Service Unavailable.

All expensive-view slots are in use, the action receipt cache is full, or your `Config.RateLimit` callback returned an error.

## admin-confirmation-required

`admin_confirmation_required`, 422 Unprocessable Entity.

An action commit lacked its required confirmation: the typed confirmation text did not match, or a required acknowledgement was missing.

## admin-cross-origin

`admin_cross_origin`, 403 Forbidden.

The request failed the console's origin checks. Every request is checked against configured origins. POST requests must also pass `http.CrossOriginProtection`.

## admin-csrf-invalid

`admin_csrf_invalid`, 403 Forbidden.

A POST authenticated by a cookie or another credential that the browser sends automatically did not carry a valid CSRF token. The token was missing, malformed or expired, or it belongs to another session.

## admin-forbidden

`admin_forbidden`, 403 Forbidden.

Middleware configured in `Config.Middleware` returned HTTP 403. The console keeps the status and does not show the middleware's message.

## admin-in-progress

`admin_in_progress`, 409 Conflict.

The same action, with the same `action_id` and input, is still running in this console.

## admin-internal

`admin_internal`, 500 Internal Server Error.

The console failed internally, or it replaced a failure that it cannot show safely. This includes 5xx errors from middleware, invalid codes or statuses from panels, and failures while building display text.

## admin-invalid-request

`admin_invalid_request`, 400 Bad Request.

The console or panel rejected a request parameter or action input. Causes include unknown or repeated parameters and malformed values. The console also uses this code when `Config.Middleware` returns HTTP 400.

## admin-method-not-allowed

`admin_method_not_allowed`, 405 Method Not Allowed.

The console does not serve this HTTP method here. It serves GET and HEAD, and POST only when actions or POST reads are enabled. The console also uses this code when `Config.Middleware` returns HTTP 405.

## admin-not-found

`admin_not_found`, 404 Not Found.

The requested panel, view or target does not exist or is not available to the signed-in principal. Both cases return the same response with an empty `detail`, so the response does not tell them apart.

## admin-not-ready

`admin_not_ready`, 503 Service Unavailable.

The OpenAPI panel has no bound report yet. Until `Bind` succeeds with the report of a successful `Mount`, every view of that panel returns this code after authorization.

## admin-rate-limited

`admin_rate_limited`, 429 Too Many Requests.

The principal sent more console requests than its rate limit allows. Each principal gets separate default buckets for reads, writes and probes. Reads allow 10 requests per second with burst 30. Writes allow 12 per minute with burst 12. Probes allow six per minute with burst six. `Config.RateLimit` replaces these buckets. The console also uses this code when `Config.Middleware` returns HTTP 429.

## admin-reason-required

`admin_reason_required`, 422 Unprocessable Entity.

The action requires a reason, and the commit did not include one.

## admin-selection-required

`admin_selection_required`, 400 Bad Request.

The console needs more selection input before it can read a view or prepare an action. No action ran.

## admin-timeout

`admin_timeout`, 504 Gateway Timeout.

A panel callback timed out or the request was canceled. `Config.Timeout` covers the entire request, including middleware. It defaults to ten seconds and accepts one millisecond through one minute.

## admin-unauthenticated

`admin_unauthenticated`, 401 Unauthorized.

The console could not authenticate the request: `Config.Authenticate` failed or returned an invalid principal, or middleware returned HTTP 401.

## binding-failed

`binding_failed`, 400 Bad Request.

The application's request binding, such as `c.Bind`, could not decode the request. The application uses this code only for a known binder failure. It does not disclose the parse error.

## body-too-large

`body_too_large`, 413 Request Entity Too Large.

The request body is larger than the server accepts. Either the `Content-Length` header or the bytes actually read exceeded the limit.

## cost-exceeds-limit

`cost_exceeds_limit`, 403 Request cost exceeds the plan's limit.

The request's cost can never fit within one of the plan's limits, because it is larger than that limit's capacity. Quota checks this before the credit balance. Quota returns this 403; it does not mean the caller lacks permission.

## credit-conflict

`credit_conflict`, 409 Credit ID was already used with a different amount.

A credit was submitted with a credit ID that was already used with a different amount. Quota checks the ID atomically before it changes the balance, so this request applied nothing.

## execution-capacity

`execution_capacity`, 503 Service Unavailable.

Execution storage reached a capacity limit, such as the tenant's limit on unresolved operations or the namespace's byte budget. The handler did not run.

## execution-unavailable

`execution_unavailable`, 503 Service Unavailable.

Execution could not use its store, or another error stopped it before the handler ran.

## forbidden

`forbidden`, 403 Forbidden.

The application refused the request under its authorization policy. It returns this code only for a refusal it knows is an authorization decision.

## idempotency-key-invalid

`idempotency_key_invalid`, 400 Bad Request.

The idempotency key header is invalid. It must be one field line of at most 300 bytes, containing one RFC 8941 string, such as `"order-42"`, or one token. Execution rejects lists and repeated lines. Nothing was recorded, and the handler did not run.

## idempotency-key-missing

`idempotency_key_missing`, 400 Bad Request.

The request has no idempotency key. The header is `Idempotency-Key` unless the operation configures another name. Nothing was recorded, and the handler did not run.

## idempotency-key-reused

`idempotency_key_reused`, 422 Unprocessable Entity.

The key already belongs to another request. This request's fingerprint differs from the first recorded request.

## idempotency-request-invalid

`idempotency_request_invalid`, 400 Bad Request.

Execution could not fingerprint the request, so it did not record it under the key. Status 413 means the body exceeds `MaxFingerprintBytes` (default 1 MiB). Other fingerprinting failures return 400. Causes include malformed input, unreadable bodies, cancellation and custom fingerprint callback failures. Nothing was recorded, and the handler did not run.

## insufficient-credits

`insufficient_credits`, 402 Request cannot be satisfied as prepaid credits are insufficient.

The prepaid credit balance does not cover the request's cost.

## invalid-request

`invalid_request`, 400 Invalid quota administration request.

A quota administration route rejected its input. Causes include unknown or repeated query parameters, an invalid period, or a body other than one JSON object of at most 64 KiB sent as `application/json`.

## operation-abandoned

`operation_abandoned`, 409 Conflict.

An operator closed the operation as abandoned, or declared it not applied without full proof. This is the operator's statement; the effect may still have happened.

## operation-disputed

`operation_disputed`, 409 Conflict.

Recorded results disagree about whether the operation applied. For example, a provider later reported success for an operation recorded as not applied. Execution marks a duplicate risk and never replays such an operation.

## operation-in-progress

`operation_in_progress`, 409 Conflict.

Another attempt of the same operation holds a live lease, so this request did not run the handler.

## operation-not-applied

`operation_not_applied`, 409 Conflict.

The operation failed, and execution holds proof that none of its declared effects were applied. No result is stored for replay.

## operation-policy-changed

`operation_policy_changed`, 409 Conflict.

The stored operation uses a different safety policy or fingerprint definition from the current configuration. Execution cannot safely compare or replay it.

## operation-response-too-large

`operation_response_too_large`, 500 Internal Server Error.

The handler ran, but its response exceeded `MaxResponseBytes` or could not be buffered. The default limit is 1 MiB. Execution could neither store nor return the response. A business effect may already have happened.

## operation-result-expired

`operation_result_expired`, 409 Conflict.

The operation finished, but its stored response passed its retention period. The record and its state may still exist; only the response bytes are gone.

## operation-result-unavailable

`operation_result_unavailable`, 409 Conflict.

The operation finished without a stored response. Storage pressure or failed redaction can cause a response to be omitted or withheld.

## operation-uncertain

`operation_uncertain`, 409 Conflict.

The result of the operation is unknown. An external send started, but its lease expired before execution recorded the outcome. Or the handler reported the outcome as uncertain. The effect may or may not have happened.

## quota-exceeded

`quota_exceeded`, 429 Request cannot be satisfied as assigned quota has been exceeded.

A quota limit denied the request: a request bucket, a day, month or billing-period quota, or a concurrency limit is used up. A denial that names no deciding limit also uses this code.

## temporary-reduced-capacity

`temporary_reduced_capacity`, 503 Service Unavailable.

A strict quota limit cannot reach its store. The answer has `Retry-After`.

## unauthenticated

`unauthenticated`, 401 Unauthorized.

The application refused the request because authentication failed or was missing. It returns this code only when it knows authentication failed. It keeps its own `WWW-Authenticate` challenge.

## unsupported-media-type

`unsupported_media_type`, 415 Unsupported Media Type.

The application's request binding does not support the request's Content-Type. The application returns this code only where it knows the binder refused the media type.

## validation-failed

`validation_failed`, 400 Bad Request.

The OpenAPI validator or your application validator rejected the request before the handler ran.
