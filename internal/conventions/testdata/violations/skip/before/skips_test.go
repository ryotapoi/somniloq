package pkg

import "testing"

func exercise(tb testing.TB, suite suite) {
	tb.Skip("old")
	suite.T().Skip("removed")
}

var raw = `
tb.Skip("raw old")
`
var quoted = "tb.Skip()"

// tb.Skip("comment")
