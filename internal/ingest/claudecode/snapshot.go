package claudecode

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

// FileSnapshot tracks physical-file owners separately from numbered text.
// Every pass reads the complete file, including unchanged non-text records.
type FileSnapshot struct {
	State       ingest.ImportState
	Records     []ingest.NormalizedRecord
	Titles      map[string]string
	AgentNames  map[string]string
	Failures    ingest.SnapshotFailures
	Diagnostics ingest.ProcessResult
	Owners      map[string]struct{}
}

// BuildSnapshots performs Claude-specific interpretation before storage writes.
// Direct-parent evidence pairs calls and results within one conversation and physical file.
// A candidate child belongs to the physical file's path root.
// Parent updates use an empty value to clear a parent and omit unobserved children.
func (a Adapter) BuildSnapshots(root string, paths []string, importedAt string, expected map[string]*ingest.ImportState) ([]FileSnapshot, map[string]string, []error, []error) {
	type toolCallKey struct {
		identity  string
		toolUseID string
	}

	sort.Strings(paths)
	var files []FileSnapshot
	var readErrors, diagnostics []error
	candidates := map[string]map[string]bool{}
	repoCache := map[string]string{}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			readErrors = append(readErrors, fmt.Errorf("%s: %w", path, err))
			continue
		}
		sum := sha256.Sum256(data)
		f := FileSnapshot{State: ingest.ImportState{JSONLPath: path, Source: ingest.SourceClaudeCode, FileSize: int64(len(data)), LastOffset: int64(len(data)), ContentHash: hex.EncodeToString(sum[:]), ImportedAt: importedAt}, Titles: map[string]string{}, AgentNames: map[string]string{}, Owners: map[string]struct{}{}}
		old := expected[path]
		if old == nil || old.ContentHash != f.State.ContentHash {
			f.Failures = ingest.NewSnapshotFailures(data, old)
		}
		rootID := strings.TrimSuffix(filepath.Base(path), ".jsonl")
		agent := ""
		if filepath.Base(filepath.Dir(path)) == "subagents" {
			rootID = filepath.Base(filepath.Dir(filepath.Dir(path)))
			agent = strings.TrimSuffix(strings.TrimPrefix(filepath.Base(path), "agent-"), ".jsonl")
		}
		calls := map[toolCallKey]bool{}
		results := map[toolCallKey][]string{}
		var offset int64
		lineNumber := 0
		_, err = ingest.ForEachLine(bytes.NewReader(data), -1, func(line []byte) error {
			lineNumber++
			at := offset
			offset += int64(len(line))
			fail := func(err error) {
				f.Failures.Add(at, func() error { return fmt.Errorf("%s:%d: %w", path, lineNumber, err) })
				if line[len(line)-1] != '\n' {
					f.State.LastOffset = at
				}
			}
			if len(bytes.TrimSpace(line)) == 0 {
				return nil
			}
			rec, err := ParseRecord(line)
			if err != nil {
				fail(err)
				return nil
			}
			if agent != "" && (rec.Type == "user" || rec.Type == "assistant") && rec.AgentID != agent {
				fail(fmt.Errorf("agentId does not match physical subagent identity %q", agent))
				return nil
			}
			identity := ingest.Identity(rec.SessionID)
			if agent != "" {
				identity = ingest.Identity(rootID, agent)
			}
			switch rec.Type {
			case "custom-title":
				f.Titles[identity] = rec.CustomTitle
			case "agent-name":
				f.AgentNames[identity] = rec.AgentName
			case "user", "assistant":
				repo, ok := repoCache[rec.CWD]
				if !ok {
					repo = a.resolveRepoPath(rec.CWD)
					repoCache[rec.CWD] = repo
				}
				normalized, err := NormalizeRecord(rec, repo)
				if err != nil {
					fail(err)
					return nil
				}
				if strings.TrimSpace(normalized.Message.Content) == "" {
					normalized.Session.StartedAt = ""
					normalized.Session.EndedAt = ""
				}
				normalized.Session.Identity = identity
				normalized.Message.Identity = identity
				if agent != "" {
					normalized.Session.RootIdentity = ingest.Identity(rootID)
				}
				rel, _ := filepath.Rel(root, path)
				normalized.Message.OriginPath = filepath.ToSlash(rel)
				normalized.Message.OriginLine = lineNumber
				normalized.Message.Membership = "body"
				f.Records = append(f.Records, *normalized)
				var envelope MessageEnvelope
				_ = json.Unmarshal(rec.Message, &envelope)
				var blocks []ContentBlock
				_ = json.Unmarshal(envelope.Content, &blocks)
				var result struct {
					AgentID string `json:"agentId"`
				}
				_ = json.Unmarshal(rec.ToolUseResult, &result)
				for _, block := range blocks {
					if rec.Type == "assistant" && block.Type == "tool_use" && (block.Name == "Agent" || block.Name == "Task") && block.ID != "" {
						calls[toolCallKey{identity: identity, toolUseID: block.ID}] = true
					}
					if rec.Type == "user" && block.Type == "tool_result" && block.ToolUseID != "" && result.AgentID != "" {
						key := toolCallKey{identity: identity, toolUseID: block.ToolUseID}
						results[key] = append(results[key], result.AgentID)
					}
				}
			}
			return nil
		})
		if err != nil {
			readErrors = append(readErrors, fmt.Errorf("%s: %w", path, err))
			continue
		}
		// Resolve cursor diagnostics now so raw bytes do not survive alongside
		// every file's normalized records until the storage transaction ends.
		if old == nil || old.ContentHash != f.State.ContentHash {
			f.Diagnostics = f.Failures.Diagnostics
		}
		for call, agents := range results {
			if !calls[call] {
				continue
			}
			for _, childAgent := range agents {
				child := ingest.Identity(rootID, childAgent)
				if candidates[child] == nil {
					candidates[child] = map[string]bool{}
				}
				candidates[child][call.identity] = true
			}
		}
		files = append(files, f)
	}
	parents, relationDiagnostics := resolveParents(candidates)
	diagnostics = append(diagnostics, relationDiagnostics...)
	parentUpdates := map[string]string{}
	firstBlocksByOwner := map[string]map[string][]string{}
	for i := range files {
		f := &files[i]
		records := f.Records[:0]
		for _, r := range f.Records {
			identity := r.Session.Identity
			if parent, observed := parents[identity]; observed || r.Session.RootIdentity == "" {
				parentUpdates[identity] = parent
			}
			f.Owners[identity] = struct{}{}
			if strings.TrimSpace(r.Message.Content) != "" {
				firstBlocks := firstBlocksByOwner[identity]
				if firstBlocks == nil {
					firstBlocks = map[string][]string{}
					firstBlocksByOwner[identity] = firstBlocks
				}
				if blocks, exists := firstBlocks[r.Message.UUID]; exists {
					if len(diagnostics) < ingest.MaxUnparsedDiagnostics && !slices.Equal(blocks, r.Message.Blocks) {
						diagnostics = append(diagnostics, fmt.Errorf("%s:%d: duplicate UUID %q has different body text", f.State.JSONLPath, r.Message.OriginLine, r.Message.UUID))
					}
					continue
				}
				firstBlocks[r.Message.UUID] = r.Message.Blocks
				r.Message.Number = len(firstBlocks)
			}
			records = append(records, r)
		}
		clear(f.Records[len(records):])
		f.Records = records
	}
	return files, parentUpdates, readErrors, diagnostics
}

func resolveParents(candidates map[string]map[string]bool) (map[string]string, []error) {
	parents := map[string]string{}
	var diagnostics []error
	keys := make([]string, 0, len(candidates))
	for child := range candidates {
		keys = append(keys, child)
	}
	sort.Strings(keys)
	for _, child := range keys {
		choices := candidates[child]
		if len(choices) != 1 {
			parents[child] = ""
			diagnostics = append(diagnostics, fmt.Errorf("%s: conflicting direct parents; retained unresolved", child))
			continue
		}
		for parent := range choices {
			parents[child] = parent
		}
	}
	for _, child := range cyclicParents(parents) {
		parents[child] = ""
		diagnostics = append(diagnostics, cyclicParentDiagnostic(child))
	}
	return parents, diagnostics
}

// RejectNewParentCycles clears updates that would close a cycle through saved edges.
func RejectNewParentCycles(updates, saved map[string]string) []error {
	combined := maps.Clone(saved)
	maps.Copy(combined, updates)
	var diagnostics []error
	for _, child := range cyclicParents(combined) {
		if parent, observed := updates[child]; observed && parent != saved[child] {
			updates[child] = ""
			diagnostics = append(diagnostics, cyclicParentDiagnostic(child))
		}
	}
	return diagnostics
}

func cyclicParentDiagnostic(child string) error {
	return fmt.Errorf("%s: cyclic direct parent; retained unresolved", child)
}

func cyclicParents(parents map[string]string) []string {
	var cyclic []string
	visited := map[string]string{}
	for child := range parents {
		node := child
		for node != "" {
			if start, seen := visited[node]; seen {
				if start == child {
					cyclic = append(cyclic, node)
					for next := parents[node]; next != node; next = parents[next] {
						cyclic = append(cyclic, next)
					}
				}
				break
			}
			visited[node] = child
			node = parents[node]
		}
	}
	sort.Strings(cyclic)
	return cyclic
}
