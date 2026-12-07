package codex

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type FileReport struct {
	Path         string
	RelativePath string
	Failures     ingest.SnapshotFailures
	AwaitingTail bool
}

// Group is a canonical snapshot of every discovered rollout for one owner.
// No SQLite work happens until all of its records have been validated.
type Group struct {
	Session  ingest.SessionMeta
	Messages []ingest.NormalizedMessage
	States   []ingest.ImportState
	// EmptyPaths retain valid owner evidence without advancing bodyless cursors.
	EmptyPaths []string
	Reports    []FileReport
	Err        error
	Files      int
}

type collector struct {
	meta     *ingest.SessionMeta
	messages []ingest.NormalizedMessage
	state    ingest.ImportState
}

func (c *collector) UpsertSession(meta ingest.SessionMeta, _ string) error {
	if c.meta == nil {
		m := meta
		m.StartedAt = ""
		m.EndedAt = ""
		c.meta = &m
	}
	return nil
}
func (c *collector) InsertMessage(m ingest.NormalizedMessage) error {
	c.messages = append(c.messages, m)
	return nil
}
func (c *collector) UpsertImportState(s ingest.ImportState) error { c.state = s; return nil }
func (c *collector) Commit() error                                { return nil }
func (c *collector) Rollback() error                              { return nil }

// HashFile streams the whole rollout without retaining its body. The caller
// can reuse buf across files when checking saved import cursors.
func HashFile(path string, buf []byte) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hash := sha256.New()
	// Hide File.WriteTo so CopyBuffer actually reuses the caller's buffer.
	if _, err := io.CopyBuffer(hash, struct{ io.Reader }{file}, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// BuildImportIndex identifies owners and checks that every discovered file can
// be read before an ordinary import changes any saved conversation. Reports
// contain paths only; body bytes are loaded later, one owner at a time.
func (a Adapter) BuildImportIndex(paths []string) ([]Group, []error) {
	paths = append([]string(nil), paths...)
	sort.Strings(paths)
	var groups []Group
	var errs []error
	indexes := map[string]int{}
	for _, path := range paths {
		id, err := readImportOwner(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		index, ok := indexes[id]
		if id == "" || !ok {
			index = len(groups)
			if id != "" {
				indexes[id] = index
			}
			groups = append(groups, Group{Session: ingest.SessionMeta{SessionID: id}})
		}
		groups[index].Reports = append(groups[index].Reports, FileReport{Path: path})
	}
	return groups, errs
}

func readImportOwner(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	r := bufio.NewReader(f)
	var id string
	for {
		line, readErr := r.ReadBytes('\n')
		if readErr != nil && readErr != io.EOF {
			return "", readErr
		}
		if id == "" && len(bytes.TrimSpace(line)) > 0 {
			if rec, err := ParseRecord(line); err == nil && rec.Type == "session_meta" {
				if meta, err := parseSessionMeta(rec); err == nil {
					id = meta.SessionID
				}
			}
		}
		if id != "" {
			_, err := io.Copy(io.Discard, r)
			return id, err
		}
		if readErr != nil {
			if readErr == io.EOF {
				return "", nil
			}
			return "", readErr
		}
	}
}

// BuildGroups reads full snapshots so edits to earlier rollouts renumber the
// entire owner rather than append records in import encounter order. Expected
// cursors bound new diagnostics; nil reports all failures.
func (a Adapter) BuildGroups(root string, paths []string, importedAt string, expected map[string]*ingest.ImportState) ([]Group, []error) {
	resolveRepoPath := memoizeRepoResolver(a.resolveRepoPath)
	paths = append([]string(nil), paths...)
	sort.Slice(paths, func(i, j int) bool {
		x, _ := filepath.Rel(root, paths[i])
		y, _ := filepath.Rel(root, paths[j])
		return x < y
	})
	var groups []Group
	indexes := map[string]int{}
	var errs []error
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		c := &collector{}
		h := &fileHandler{resolveRepoPath: resolveRepoPath, importedAt: importedAt}
		h.failures = ingest.NewSnapshotFailures(data, expected[path])
		h.path = path
		var unfinishedTail int64
		_, err = ingest.ForEachLine(bytes.NewReader(data), -1, func(line []byte) error {
			outcome, err := h.HandleLine(c, line)
			if err != nil {
				return err
			}
			if outcome.Outcome == ingest.LineUnparsed && line[len(line)-1] != '\n' {
				unfinishedTail = int64(len(line))
			}
			return nil
		})
		if len(c.messages) > 0 {
			c.state = ingest.ImportState{JSONLPath: path, Source: ingest.SourceCodex, FileSize: int64(len(data)), LastOffset: int64(len(data)) - unfinishedTail, ImportedAt: importedAt}
		}
		if c.meta == nil {
			c.meta = h.meta
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		sum := sha256.Sum256(data)
		rel, _ := filepath.Rel(root, path)
		report := FileReport{Path: path, RelativePath: filepath.ToSlash(rel), Failures: h.failures}
		if c.state.JSONLPath == "" && h.failures.Count == 1 && unfinishedTail != 0 {
			tail := data[int64(len(data))-unfinishedTail:]
			report.AwaitingTail = json.NewDecoder(bytes.NewReader(tail)).Decode(new(json.RawMessage)) == io.ErrUnexpectedEOF
		}
		if c.meta == nil || (c.state.JSONLPath == "" && h.failures.Count > 0 && !report.AwaitingTail) {
			g := Group{Files: 1, Reports: []FileReport{report}}
			if c.meta != nil {
				g.Session.SessionID = c.meta.SessionID
			}
			groups = append(groups, g)
			continue
		}
		id := c.meta.SessionID
		index, ok := indexes[id]
		if !ok {
			index = len(groups)
			indexes[id] = index
			groups = append(groups, Group{Session: *c.meta})
		}
		g := &groups[index]
		g.Files++
		if g.Session.ParentSessionID != c.meta.ParentSessionID {
			g.Err = fmt.Errorf("%s: conflicting explicit parent references", id)
		}
		c.state.ContentHash = hex.EncodeToString(sum[:])
		if c.state.JSONLPath != "" {
			g.States = append(g.States, c.state)
		} else if !report.AwaitingTail {
			g.EmptyPaths = append(g.EmptyPaths, path)
		}
		g.Reports = append(g.Reports, report)
		for _, m := range c.messages {
			m.OriginPath = report.RelativePath
			g.Messages = append(g.Messages, m)
		}
	}
	for i := range groups {
		g := &groups[i]
		g.Canonicalize()
	}
	return groups, errs
}

// Canonicalize orders physical records and applies owner-body deduplication and numbering.
// Ordinary import also uses it when merging saved records from missing rollouts.
func (g *Group) Canonicalize() {
	sort.SliceStable(g.Messages, func(i, j int) bool {
		a, b := g.Messages[i], g.Messages[j]
		if a.OriginPath != b.OriginPath {
			return a.OriginPath < b.OriginPath
		}
		return a.OriginLine < b.OriginLine
	})
	seen := map[string]int{}
	number := 0
	messages := g.Messages[:0]
	for _, m := range g.Messages {
		// Context and unresolved records retain their physical provenance. Only
		// owner body participates in payload-ID deduplication and numbering.
		if m.Membership == "body" {
			if m.PayloadID != "" {
				if index, ok := seen[m.PayloadID]; ok {
					if !samePayload(messages[index], m) {
						g.Err = fmt.Errorf("%s: conflicting payload ID %q", g.Session.SessionID, m.PayloadID)
					}
					continue
				}
				seen[m.PayloadID] = len(messages)
			}
			number++
			m.Number = number
		} else {
			m.Number = 0
		}
		messages = append(messages, m)
	}
	g.Messages = messages
}

func samePayload(a, b ingest.NormalizedMessage) bool {
	if a.Role != b.Role || a.Timestamp != b.Timestamp || (a.Blocks == nil) != (b.Blocks == nil) || len(a.Blocks) != len(b.Blocks) {
		return false
	}
	for i := range a.Blocks {
		if a.Blocks[i] != b.Blocks[i] {
			return false
		}
	}
	return true
}
