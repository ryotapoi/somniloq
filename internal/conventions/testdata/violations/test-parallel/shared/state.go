package shared

import "os"

type Environment[T any] struct{}

func (env Environment[T]) Change() {
	changeEnvironment[T](env, false)
}

func changeEnvironment[T any](env Environment[T], repeat bool) {
	if repeat {
		env.Change()
	}
	setEnvironment()
}

func setEnvironment() {
	_ = os.Setenv("TEST_PROCESS_STATE", "value")
}

type Unchanged struct{}

func (Unchanged) Change() {}
