//go:build integration && !unit

package pkg

func testIntegration(s integrationSuite) {
	s.T().Skip("old integration fixture")
}
