package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func decodeJSONArray(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	var got []map[string]any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, data)
	}
	return got
}

func decodeShowItems(t *testing.T, data []byte) []any {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(data, &envelope); err != nil {
		t.Fatal(err)
	}
	items, ok := envelope["items"].([]any)
	if !ok {
		t.Fatalf("items must be array: %s", data)
	}
	if len(envelope) != 7 || envelope["total"] != float64(len(items)) || envelope["count"] != float64(len(items)) || envelope["limit"] != nil || envelope["offset"] != float64(0) || envelope["hasMore"] != false || envelope["nextOffset"] != nil {
		t.Fatalf("envelope: %s", data)
	}
	return items
}
func TestProjectsRejectsUnknownFormatBeforeDB(t *testing.T) {
	var out, errOut bytes.Buffer
	code, err := projectsCmd([]string{"--format", "xml"}, func() (*core.ReadDB, error) {
		t.Fatal("DB opened for unknown format")
		return nil, nil
	}, config{}, &out, &errOut)
	if code != 1 || err == nil || !strings.Contains(err.Error(), "unknown format") || out.Len() != 0 {
		t.Fatalf("unknown format: %d %v %q", code, err, out.String())
	}
}
