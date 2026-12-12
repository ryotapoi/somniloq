package pkg

import "testing"

type suite struct{ tb testing.TB }

func (suite suite) T() testing.TB { return suite.tb }
