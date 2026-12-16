package replacement

func resetCallback() func() {
	return func() {
		ReplaceClock = defaultClock
	}
}

func resetIndirectly() {
	resetCallback()()
}
