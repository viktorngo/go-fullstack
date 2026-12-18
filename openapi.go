package boilerplate

import _ "embed"

// OpenAPI is the generated specification for the REST server.
//
//go:embed openapi.yaml
var OpenAPI string
