package cursoragent

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type rawRecord struct {
	Role    string          `json:"role"`
	Message json.RawMessage `json:"message"`
}

type messageEnvelope struct {
	Content json.RawMessage `json:"content"`
}

type contentBlock struct {
	Type string          `json:"type"`
	Text json.RawMessage `json:"text"`
}

func classifyLine(line []byte, sessionID, path string, lineNumber int) (*ingest.NormalizedRecord, bool, error) {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil, false, nil
	}
	// Struct field matching would let a differently cased key override type.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return nil, false, err
	}
	if rawType := fields["type"]; len(rawType) > 0 && rawType[0] == '"' {
		var recordType string
		if json.Unmarshal(rawType, &recordType) == nil && recordType == "turn_ended" {
			return nil, false, nil
		}
	}
	var record rawRecord
	if err := json.Unmarshal(trimmed, &record); err != nil {
		return nil, false, err
	}
	if record.Role != "user" && record.Role != "assistant" {
		return nil, false, nil
	}
	normalized, err := normalizeRecord(record, sessionID, path, lineNumber)
	if err != nil {
		return nil, false, err
	}
	return normalized, strings.TrimSpace(normalized.Message.Content) != "", nil
}

func normalizeRecord(record rawRecord, sessionID, path string, lineNumber int) (*ingest.NormalizedRecord, error) {
	var envelope messageEnvelope
	if err := json.Unmarshal(record.Message, &envelope); err != nil {
		return nil, err
	}

	blocks, err := extractTextBlocks(envelope.Content)
	if err != nil {
		return nil, err
	}
	return &ingest.NormalizedRecord{
		Session: ingest.SessionMeta{
			Source:    ingest.SourceCursorAgent,
			SessionID: sessionID,
		},
		Message: ingest.NormalizedMessage{
			UUID:       messageUUID(path, lineNumber),
			Source:     ingest.SourceCursorAgent,
			SessionID:  sessionID,
			Role:       record.Role,
			Content:    strings.Join(blocks, "\n\n"),
			Blocks:     blocks,
			OriginPath: path,
			OriginLine: lineNumber,
			Membership: "body",
		},
	}, nil
}

func extractTextBlocks(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, fmt.Errorf("content must be an array")
	}
	var blocks []contentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, err
	}

	var texts []string
	for _, block := range blocks {
		if block.Type != "text" {
			continue
		}
		if len(block.Text) == 0 || bytes.Equal(bytes.TrimSpace(block.Text), []byte("null")) {
			return nil, fmt.Errorf("text block: text must be a string")
		}
		var text string
		if err := json.Unmarshal(block.Text, &text); err != nil {
			return nil, fmt.Errorf("text block: %w", err)
		}
		texts = append(texts, text)
	}
	return texts, nil
}

func messageUUID(path string, lineNumber int) string {
	sum := sha256.Sum256([]byte(string(ingest.SourceCursorAgent) + "\x00" + path + "\x00" + strconv.Itoa(lineNumber)))
	return "cursor_agent:" + hex.EncodeToString(sum[:])
}
