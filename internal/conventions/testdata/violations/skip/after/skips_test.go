package pkg

import "testing"

func exercise(tb testing.TB, b *testing.B, suite suite, t unrelated) {
	tb.Skipf("new")
	b.SkipNow()
	suite.T().Skip("fake")
	t.Skip("also fake")
}

var raw = `
tb.SkipNow()
`
var quoted = "tb.SkipNow()"

// tb.SkipNow()
