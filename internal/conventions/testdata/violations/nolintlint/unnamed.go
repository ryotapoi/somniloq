package fixture

import "regexp"

var _ = regexp.MustCompile("[") //nolint // Intentionally invalid input.
