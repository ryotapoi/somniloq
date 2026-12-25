package claudecode

import (
	"slices"
	"testing"
)

func TestParseMessagePreservesTextBlocks(t *testing.T) {
	for _, tc := range []struct {
		name, content, text string
		blocks              []string
	}{
		{"mixed array", `[{"type":"text","text":" first "},{"type":"tool_result","content":"ignored"},{"type":"text","text":" second "}]`, " first \n\n second ", []string{" first ", " second "}},
		{"null", `null`, "", []string{""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, err := ParseRecord([]byte(`{"type":"user","uuid":"u1","parentUuid":"p1","sessionId":"s1","message":{"role":"user","content":` + tc.content + `}}`))
			if err != nil {
				t.Fatal(err)
			}
			msg, _, err := ParseMessage(rec)
			if err != nil {
				t.Fatal(err)
			}
			if msg.Content != tc.text || !slices.Equal(msg.Blocks, tc.blocks) || msg.Timestamp != "" || msg.ParentUUID == nil || *msg.ParentUUID != "p1" {
				t.Fatalf("message = %+v", msg)
			}
		})
	}
}
