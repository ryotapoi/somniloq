package claudecode

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type RawRecord struct {
	Type          string          `json:"type"`
	UUID          string          `json:"uuid"`
	ParentUUID    *string         `json:"parentUuid"`
	SessionID     string          `json:"sessionId"`
	Timestamp     string          `json:"timestamp"`
	CWD           string          `json:"cwd"`
	GitBranch     string          `json:"gitBranch"`
	Version       string          `json:"version"`
	IsSidechain   bool            `json:"isSidechain"`
	Message       json.RawMessage `json:"message"`
	CustomTitle   string          `json:"customTitle"`
	AgentID       string          `json:"agentId"`
	ToolUseResult json.RawMessage `json:"toolUseResult"`
	AgentName     string          `json:"agentName"`
}

type MessageEnvelope struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

// Claude Code and Codex recognize different block types (ADR 0023).
type ContentBlock struct {
	Type      string `json:"type"`
	Text      string `json:"text"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ToolUseID string `json:"tool_use_id"`
}

func ParseRecord(line []byte) (*RawRecord, error) {
	var rec RawRecord
	if err := json.Unmarshal(line, &rec); err != nil {
		return nil, err
	}
	return &rec, nil
}

func NormalizeRecord(rec *RawRecord, repoPath string) (*ingest.NormalizedRecord, []ContentBlock, error) {
	if rec.SessionID == "" {
		return nil, nil, errors.New("sessionId is missing or empty")
	}
	if rec.UUID == "" {
		return nil, nil, errors.New("uuid is missing or empty")
	}

	msg, blocks, err := ParseMessage(rec)
	if err != nil {
		return nil, nil, err
	}

	return &ingest.NormalizedRecord{
		Session: ingest.SessionMeta{
			Source:    ingest.SourceClaudeCode,
			SessionID: rec.SessionID,
			CWD:       rec.CWD,
			RepoPath:  repoPath,
			GitBranch: rec.GitBranch,
			Version:   rec.Version,
			StartedAt: rec.Timestamp,
			EndedAt:   rec.Timestamp,
		},
		Message: *msg,
	}, blocks, nil
}

func ParseMessage(rec *RawRecord) (*ingest.NormalizedMessage, []ContentBlock, error) {
	var env MessageEnvelope
	if err := json.Unmarshal(rec.Message, &env); err != nil {
		return nil, nil, err
	}

	texts, blocks, err := decodeContent(env.Content)
	if err != nil {
		return nil, nil, err
	}

	return &ingest.NormalizedMessage{
		UUID:        rec.UUID,
		Source:      ingest.SourceClaudeCode,
		ParentUUID:  rec.ParentUUID,
		SessionID:   rec.SessionID,
		Role:        env.Role,
		Content:     strings.Join(texts, "\n\n"),
		Blocks:      texts,
		Timestamp:   rec.Timestamp,
		IsSidechain: rec.IsSidechain,
	}, blocks, nil
}

func decodeContent(raw json.RawMessage) ([]string, []ContentBlock, error) {
	if bytes.HasPrefix(raw, []byte(`"`)) || bytes.Equal(raw, []byte("null")) {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, nil, err
		}
		return []string{text}, nil, nil
	}

	var blocks []ContentBlock
	if err := json.Unmarshal(raw, &blocks); err != nil {
		return nil, nil, err
	}

	var texts []string
	for _, b := range blocks {
		if b.Type == "text" {
			texts = append(texts, b.Text)
		}
	}
	return texts, blocks, nil
}
