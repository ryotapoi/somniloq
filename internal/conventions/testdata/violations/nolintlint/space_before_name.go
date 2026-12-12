package fixture

import "regexp"

var _ = regexp.MustCompile("[") //nolint: staticcheck // Intentionally invalid input.
