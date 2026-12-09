// Package openapi embeds the OpenAPI 3.1 document so it is served by the
// same binary that implements the API.
package openapi

import _ "embed"

// Spec is the raw JSON of the OpenAPI document.
//
//go:embed openapi.json
var Spec []byte
