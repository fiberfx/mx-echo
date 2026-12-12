// SPDX-License-Identifier: MIT
// SPDX-FileCopyrightText: © 2015 LabStack LLC and Echo contributors

package route_test

import (
	"fmt"

	"code.jonnify.com/mx-echo/v7/route"
)

func ExampleRoutes_Reverse() {
	routes := route.Routes{
		{Name: "file", Method: "GET", Path: "/users/:id/files/*", Parameters: []string{"id", "*"}},
	}
	captures := route.PathValues{{Name: "id", Value: "42"}, {Name: "*", Value: "docs/index.html"}}
	path, err := routes.Reverse("file", captures.GetOr("id", ""), captures.GetOr("*", ""))
	if err != nil {
		panic(err)
	}
	fmt.Println(path)
	// Output: /users/42/files/docs/index.html
}
