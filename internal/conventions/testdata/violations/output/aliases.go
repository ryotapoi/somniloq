package output

func writeJSON(any, any) int              { return 0 }
func writeSearchDetailJSON(any, any)      {}
func writePageTSVHeader(any, any, string) {}

var _ = writeJSON(nil, 1)

func registered() {
	(writeJSON)(nil, 2)
}

func missing() {}

func unregistered() {
	writeSearchDetailJSON(nil, 3)
	alias := writeJSON
	alias(nil, 4)
}

func throughSelector() {
	holder := struct{ writePageTSVHeader func(any, any, string) }{writePageTSVHeader}
	holder.writePageTSVHeader(nil, nil, "extra")
}

func sameNames() {
	holder := struct{ writeJSON func(any, any) }{func(any, any) {}}
	holder.writeJSON(nil, 5)
	writePageTSVHeader := func(any, any, string) {}
	writePageTSVHeader(nil, nil, "unrelated")
}
