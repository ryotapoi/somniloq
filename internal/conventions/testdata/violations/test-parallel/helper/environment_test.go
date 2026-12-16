package helper_test

import (
	"testing"

	"github.com/ryotapoi/somniloq/internal/conventions/testdata/violations/test-parallel/shared"
)

func TestEnvironment(t *testing.T) {
	shared.Environment[int]{}.Change()
}
