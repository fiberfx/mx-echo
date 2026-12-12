// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2026 Jonnify

package route_test

import (
	"reflect"
	"testing"

	"code.jonnify.com/mx-echo/v7"
	"code.jonnify.com/mx-echo/v7/route"
)

// Both spellings must be assignable without conversions.
var (
	_ route.Info       = echo.RouteInfo{}
	_ echo.RouteInfo   = route.Info{}
	_ route.Routes     = echo.Routes{}
	_ echo.Routes      = route.Routes{}
	_ route.PathValue  = echo.PathValue{}
	_ echo.PathValue   = route.PathValue{}
	_ route.PathValues = echo.PathValues{}
	_ echo.PathValues  = route.PathValues{}
)

func TestEchoAliases(t *testing.T) {
	for name, value := range map[string]any{
		"Info":       echo.RouteInfo{},
		"Routes":     echo.Routes{},
		"PathValue":  echo.PathValue{},
		"PathValues": echo.PathValues{},
	} {
		typ := reflect.TypeOf(value)
		if typ.Name() != name || typ.PkgPath() != "code.jonnify.com/mx-echo/v7/route" {
			t.Errorf("got %s.%s, want code.jonnify.com/mx-echo/v7/route.%s", typ.PkgPath(), typ.Name(), name)
		}
	}
}
