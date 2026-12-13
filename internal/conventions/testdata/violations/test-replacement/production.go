package replacement

var ReplaceClock = defaultClock
var ordinary = defaultClock

func defaultClock() string { return "original" }

func reset() {
	ReplaceClock = defaultClock
	ordinary = defaultClock
	ReplaceClock := defaultClock
	ReplaceClock = func() string { return "local" }
	_ = ReplaceClock()
}
