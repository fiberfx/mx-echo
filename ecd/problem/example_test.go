// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package problem_test

import (
	"errors"
	"fmt"

	"code.jonnify.com/mx-echo/v7/ecd/problem"
)

// A built-in code names its type URI, its titles and its HTTP status.
func ExampleLookup() {
	d, ok := problem.Lookup("quota_exceeded")
	fmt.Println(ok, d.Status, d.Code)
	fmt.Println(d.Type)
	fmt.Println(d.Title)

	_, ok = problem.Lookup("no_such_code")
	fmt.Println(ok)
	// Output:
	// true 429 quota_exceeded
	// https://iana.org/assignments/http-problem-types#quota-exceeded
	// Request cannot be satisfied as assigned quota has been exceeded
	// false
}

// Application code raises one of the six application codes with a detail of its own; a renderer reads Problem.
func ExampleNewError() {
	err, cerr := problem.NewError("validation_failed", "title: at most 200 bytes")
	if cerr != nil {
		panic(cerr)
	}
	fmt.Println(err)
	d := err.Problem()
	fmt.Println(d.Status, d.Code, d.Detail)
	// Output:
	// problem: validation_failed: title: at most 200 bytes
	// 400 validation_failed title: at most 200 bytes
}

// A code outside the six application codes is refused with a ConfigError naming the argument.
func ExampleNewError_refused() {
	_, err := problem.NewError("quota_exceeded", "")
	var cerr *problem.ConfigError
	fmt.Println(errors.As(err, &cerr), cerr.Field)
	// Output: true code
}
