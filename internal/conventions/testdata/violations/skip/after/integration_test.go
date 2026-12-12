//go:build integration && !unit

package pkg

func testIntegration(s integrationSuite) {
	s.T().Skip("requires integration fixture")
	unrelated{}.Skip("fake integration skip")
}
