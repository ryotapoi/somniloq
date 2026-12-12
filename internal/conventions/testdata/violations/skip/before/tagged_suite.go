//go:build integration && !unit

package pkg

import "testing"

type integrationSuite struct{ tb testing.TB }

func (s integrationSuite) T() testing.TB { return s.tb }
