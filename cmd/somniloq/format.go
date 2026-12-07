package main

import (
	"encoding/json"
	"fmt"
	"io"
)

func writeUsageError(w io.Writer, message string) {
	fmt.Fprintf(w, "error: %s\n", message)
}

func writePageTSVHeader(out io.Writer, metadata pageMetadata, header string) error {
	data, err := json.Marshal(metadata)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "# page\t%s\n%s\n", data, header)
	return err
}
