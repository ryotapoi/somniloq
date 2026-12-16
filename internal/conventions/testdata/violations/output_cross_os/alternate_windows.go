package output

func allowed() {
	writeJSON := func(any) {}
	writeJSON(2)
}

func unregistered() {
	writeJSON(3)
}
