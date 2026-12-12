// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package route_test

import (
	"reflect"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/route"
)

// Both spellings must be assignable without conversions.
var (
	_ route.RouteInfo  = echo.RouteInfo{}
	_ echo.RouteInfo   = route.RouteInfo{}
	_ route.Routes     = echo.Routes{}
	_ echo.Routes      = route.Routes{}
	_ route.PathValue  = echo.PathValue{}
	_ echo.PathValue   = route.PathValue{}
	_ route.PathValues = echo.PathValues{}
	_ echo.PathValues  = route.PathValues{}
)

func TestEchoAliases(t *testing.T) {
	for _, v := range []any{echo.RouteInfo{}, echo.Routes{}, echo.PathValue{}, echo.PathValues{}} {
		if got := reflect.TypeOf(v).PkgPath(); got != "code.jonnify.com/mx-echo/v7/route" {
			t.Errorf("%T is defined in %q, want the route package", v, got)
		}
	}
}
