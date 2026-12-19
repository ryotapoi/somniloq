package main

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"
)

func writeDiagnostic(out io.Writer, prefix, message string) error {
	if strings.ContainsFunc(message, func(r rune) bool {
		return unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp)
	}) {
		message = strconv.Quote(message)
	}
	_, err := fmt.Fprintf(out, "%s%s\n", prefix, message)
	return err
}

func writeUsageError(w io.Writer, message string) {
	writeDiagnostic(w, "error: ", message)
}

func writePageTSVHeader(out io.Writer, metadata pageMetadata, header string) error {
	data, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "# page\t%s\n%s\n", data, header)
	return err
}
