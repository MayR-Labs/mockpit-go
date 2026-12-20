// Package schema embeds the JSON Schema for mockpit config files.
package schema

import _ "embed"

// JSON is schema/mockpit.schema.json
//
//go:embed mockpit.schema.json
var JSON []byte
