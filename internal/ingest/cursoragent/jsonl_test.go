package cursoragent

import (
	"encoding/json"
	"testing"
)

func TestExtractTextBlocksRejectsNonStringTextWithoutPartialContent(t *testing.T) {
	for _, content := range []json.RawMessage{
		json.RawMessage(`[{"type":"text","text":"kept?"},{"type":"text","text":42}]`),
		json.RawMessage(`[{"type":"text","text":null}]`),
		json.RawMessage(`null`),
	} {
		if got, err := extractTextBlocks(content); err == nil || len(got) != 0 {
			t.Errorf("extractTextBlocks(%s) = %v, %v; want no blocks and error", content, got, err)
		}
	}
}

func TestClassifyLinePreservesBlocksAndUnknownMetadata(t *testing.T) {
	got, hasBody, err := classifyLine([]byte(`{"role":"assistant","message":{"content":[{"type":"text","text":" first "},{"type":"tool_use","id":"tool"},{"type":"text","text":" second "}]}}`), "session", "/logs/session.jsonl", 8)
	if err != nil || !hasBody || got == nil {
		t.Fatalf("classifyLine = %+v, %t, %v; want body", got, hasBody, err)
	}
	msg := got.Message
	if msg.Content != " first \n\n second " || len(msg.Blocks) != 2 || msg.Blocks[0] != " first " || msg.Blocks[1] != " second " || msg.Timestamp != "" || msg.OriginPath != "/logs/session.jsonl" || msg.OriginLine != 8 || got.Session.RepoPath != "" {
		t.Fatalf("normalized = %+v", got)
	}
}

func TestClassifyLineUsesExactEventTypeKey(t *testing.T) {
	for _, tt := range []struct {
		name    string
		fields  string
		ignored bool
	}{
		{name: "uppercase key only", fields: `"TYPE":"turn_ended",`},
		{name: "unknown exact type", fields: `"type":"unknown","TYPE":"turn_ended",`},
		{name: "exact event type", fields: `"type":"turn_ended","TYPE":"unknown",`, ignored: true},
		{name: "escaped exact key and value", fields: `"typ\u0065":"turn_ende\u0064",`, ignored: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			line := `{` + tt.fields + `"ROLE":"assistant","MESSAGE":{"content":[{"type":"text","text":"body"}]}}`
			got, hasBody, err := classifyLine([]byte(line), "session", "/logs/session.jsonl", 1)
			if tt.ignored {
				if err != nil || hasBody || got != nil {
					t.Fatalf("classifyLine = %+v, %t, %v; want ignored", got, hasBody, err)
				}
			} else if err != nil || !hasBody || got == nil || got.Message.Content != "body" {
				t.Fatalf("classifyLine = %+v, %t, %v; want body", got, hasBody, err)
			}
		})
	}
}
