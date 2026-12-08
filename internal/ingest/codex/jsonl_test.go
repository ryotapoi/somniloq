package codex

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestNormalizeMessageTextBlocks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content json.RawMessage
		blocks  []string
		text    string
		wantErr bool
	}{
		{name: "blocks", content: json.RawMessage(`[{"type":"input_text","text":" first "},{"type":"output_text","text":"answer"},{"type":"tool_call"},{"type":"text","text":""}]`), blocks: []string{" first ", "answer", ""}, text: " first \n\nanswer\n\n"},
		{name: "null", content: json.RawMessage(`null`)},
		{name: "empty array", content: json.RawMessage(`[]`)},
		{name: "malformed", content: json.RawMessage(`{`), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			payload := &ResponseItemPayload{Role: "user", Content: tc.content}
			message, err := normalizeMessage(&RawRecord{}, payload, "owner", "rollout.jsonl", 1)
			if (err != nil) != tc.wantErr {
				t.Fatalf("normalizeMessage error = %v, wantErr %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if message != nil {
					t.Fatalf("message = %+v, want nil", message)
				}
				return
			}
			if !reflect.DeepEqual(message.Blocks, tc.blocks) || message.Content != tc.text {
				t.Fatalf("blocks = %#v, content = %q; want %#v, %q", message.Blocks, message.Content, tc.blocks, tc.text)
			}
		})
	}
}
