// Package api holds the contract of the REST API.
package api

import _ "embed"

// OpenAPI is the OpenAPI 3.1 description of /api/v1, served at
// /api/v1/openapi.yaml and checked against the router by the tests.
//
//go:embed openapi.yaml
var OpenAPI []byte
