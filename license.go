// Package hcutop provides the project license to the standalone CLI.
package hcutop

import _ "embed"

// License is included even when the program is copied without its package.
//
//go:embed LICENSE
var License string
