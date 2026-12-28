// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package mcp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"code.jonnify.com/mx-echo/v7/internal/jsonrpc"
)

// Auth says who may call an endpoint. The application issues the tokens and knows them; the endpoint asks for one,
// refuses a caller without it, and holds each tool to its scopes.
type Auth struct {
	// Check finds the caller of a request, most often by its BearerToken. The context it returns, made from the
	// request's, is the one the tools get, so it can carry the caller; the Grant says which scopes the caller's
	// credentials hold. An error of type Denied is answered as it says, and any other with 500 and no text; so is a
	// nil context without an error, for whoever finds nobody must say so.
	//
	// Check runs before the body is read. It must accept only a token that was issued for this server.
	Check func(r *http.Request) (context.Context, Grant, error)
	// Metadata is the address of the protected resource metadata (RFC 9728), where a client learns which server issues
	// tokens for this one, such as "https://example.com/.well-known/oauth-protected-resource/mcp".
	Metadata string
	// Scopes are those a client is told to ask for when it signs in. The endpoint does not require them: a tool's Scopes
	// do that.
	Scopes []string
	// MissingScopeToModel answers a call without the tool's scope with an error the model reads. When it is false the
	// answer is 403 and names the scopes in WWW-Authenticate, so that the client can ask the person for them.
	MissingScopeToModel bool
}

// Grant reports whether a caller's credentials hold a scope. It decides which scopes include others. A nil Grant holds
// none.
type Grant func(scope string) bool

// Scopes returns the Grant that holds exactly these scopes.
func Scopes(held ...string) Grant {
	return func(scope string) bool { return slices.Contains(held, scope) }
}

// Denied is an error of Auth.Check that the client is told.
type Denied struct {
	// Status is 401 when it is 0: sign in. 403 refuses a caller who has.
	Status int
	// Code is the error of RFC 6750: "invalid_token" for a token that is wrong or expired, "insufficient_scope" for one
	// that can do too little, and empty for a request without one.
	Code string
	// Reason is shown to the client, 256 bytes of it at most.
	Reason string
}

// Error returns the reason.
func (d Denied) Error() string { return d.Reason }

// BearerToken returns the token of the request's "Authorization: Bearer" header, or "" when there is none or the
// request authenticates in another way.
func BearerToken(r *http.Request) string {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 {
		return ""
	}
	fields := strings.Fields(headers[0])
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return ""
	}
	return fields[1]
}

func (a Auth) check() error {
	if a.Check == nil && (a.Metadata != "" || len(a.Scopes) > 0 || a.MissingScopeToModel) {
		return errors.New("Auth has no Check")
	}
	if a.Metadata != "" {
		if u, err := url.Parse(a.Metadata); err != nil || !u.IsAbs() || u.Host == "" || !quotable(a.Metadata) {
			return fmt.Errorf("Auth.Metadata %q is not an absolute address", a.Metadata)
		}
	}
	return a.scoped("Auth", a.Scopes)
}

// scoped checks the scopes that what needs.
func (a Auth) scoped(what string, scopes []string) error {
	for _, scope := range scopes {
		if !quotable(scope) {
			return fmt.Errorf("%s: %q is not a scope", what, scope)
		}
	}
	if len(scopes) > 0 && a.Check == nil {
		return fmt.Errorf("%s needs a scope, and Auth has no Check to say who holds it", what)
	}
	return nil
}

// quotable reports whether s has only the characters of an RFC 6749 scope, which a quoted header value holds as they
// are.
func quotable(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(c rune) bool { return c <= ' ' || c >= 0x7f || c == '"' || c == '\\' })
}

// admit asks Check for the caller. The reply is nil when the request may go on.
func (a Auth) admit(r *http.Request, o *Observation) (context.Context, Grant, *reply) {
	if a.Check == nil {
		return r.Context(), nil, nil
	}
	ctx, grant, err := a.Check(r)
	if err == nil && ctx != nil {
		return ctx, grant, nil
	}
	if err == nil {
		err = errors.New("Auth.Check returned neither a context nor an error")
	}
	if ctx == nil {
		ctx = r.Context()
	}
	var denied Denied
	if at, ok := errors.AsType[*Denied](err); ok && at != nil {
		denied = *at
	} else if !errors.As(err, &denied) {
		o.Err = err
		answer := refuse(http.StatusInternalServerError, jsonrpc.ID{}, jsonrpc.InternalError, internalError)
		return ctx, nil, &answer
	}
	if denied.Status < 400 || denied.Status > 599 {
		denied.Status = http.StatusUnauthorized
	}
	if denied.Reason == "" {
		denied.Reason = http.StatusText(denied.Status)
	}
	answer := refuse(denied.Status, jsonrpc.ID{}, jsonrpc.InvalidRequest, denied.Reason)
	if all := err.Error(); all != "" && all != answer.err.Message {
		o.Err = err
	}
	if denied.Status == http.StatusUnauthorized || denied.Code != "" {
		answer.challenge = a.challenge(denied.Code, a.Scopes)
	}
	return ctx, nil, &answer
}

// lacking are the scopes the grant does not hold.
func (g Grant) lacking(scopes []string) []string {
	var lacking []string
	for _, scope := range scopes {
		if g == nil || !g(scope) {
			lacking = append(lacking, scope)
		}
	}
	return lacking
}

// insufficient refuses what needs scopes the caller lacks. It names all it needs at once, so that the client asks once.
func (a Auth) insufficient(id jsonrpc.ID, what string, needs, lacking []string) reply {
	answer := refuse(http.StatusForbidden, id, jsonrpc.InvalidRequest, missingScope(what, lacking))
	answer.challenge = a.challenge("insufficient_scope", needs)
	return answer
}

func missingScope(what string, lacking []string) string {
	if len(lacking) == 1 {
		return what + " needs the scope " + lacking[0] + ", which this sign-in does not have"
	}
	return what + " needs the scopes " + strings.Join(lacking, ", ") + ", which this sign-in does not have"
}

// challenge writes the WWW-Authenticate header of RFC 6750 and RFC 9728.
func (a Auth) challenge(code string, scopes []string) string {
	var params []string
	if code != "" && quotable(code) {
		params = append(params, `error="`+code+`"`)
	}
	if a.Metadata != "" {
		params = append(params, `resource_metadata="`+a.Metadata+`"`)
	}
	if len(scopes) > 0 {
		params = append(params, `scope="`+strings.Join(scopes, " ")+`"`)
	}
	if len(params) == 0 {
		params = []string{`realm="mcp"`} // the scheme takes at least one parameter
	}
	return "Bearer " + strings.Join(params, ", ")
}
