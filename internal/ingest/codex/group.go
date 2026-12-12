package codex

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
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

type OwnerPaths struct {
	id    string
	paths []string
}

func (o OwnerPaths) ID() string { return o.id }

func (o OwnerPaths) Paths() []string { return append([]string(nil), o.paths...) }

type rolloutVersion struct {
	size int64
	hash string
}

type preparedRollout struct {
	path     string
	version  rolloutVersion
	repoPath string
}

type PreparedOwner struct {
	id       string
	rollouts []preparedRollout
}

type ImportPass struct {
	resolve      ingest.RepoResolver
	repositories map[string]string
}

func (a Adapter) ForImportPass() ImportPass {
	return ImportPass{resolve: a.resolveRepoPath, repositories: map[string]string{}}
}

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

func (a Adapter) BuildImportIndex(paths []string) ([]OwnerPaths, []error) {
	paths = append([]string(nil), paths...)
	sort.Strings(paths)
	var groups []OwnerPaths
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
			groups = append(groups, OwnerPaths{id: id})
		}
		groups[index].paths = append(groups[index].paths, path)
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
				if meta, _, err := parseSessionMeta(rec); err == nil {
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

func (p ImportPass) BuildGroups(root string, owner OwnerPaths, expected map[string]*ingest.ImportState) ([]Group, PreparedOwner, []error) {
	paths := owner.Paths()
	sort.Slice(paths, func(i, j int) bool {
		x, _ := filepath.Rel(root, paths[i])
		y, _ := filepath.Rel(root, paths[j])
		return x < y
	})
	prepared := PreparedOwner{id: owner.id, rollouts: make([]preparedRollout, 0, len(paths))}
	groups, errs := buildGroups(root, owner.id, paths, func(path string) (rolloutSnapshot, FileReport, error) {
		snapshot, report, version, err := readRollout(path, -1, expected[path])
		if err != nil {
			return snapshot, report, err
		}
		file := preparedRollout{path: path, version: version}
		if snapshot.meta != nil {
			cwd := snapshot.meta.CWD
			repo, cached := p.repositories[cwd]
			if !cached {
				repo = p.resolve(cwd)
				p.repositories[cwd] = repo
			}
			file.repoPath = repo
			snapshot.meta.RepoPath = repo
		}
		prepared.rollouts = append(prepared.rollouts, file)
		return snapshot, report, nil
	})
	if len(errs) > 0 {
		return nil, PreparedOwner{}, errs
	}
	return groups, prepared, nil
}

func (o PreparedOwner) Replay(root string) ([]Group, []error) {
	paths := make([]string, len(o.rollouts))
	for i, file := range o.rollouts {
		paths[i] = file.path
	}
	index := 0
	return buildGroups(root, o.id, paths, func(path string) (rolloutSnapshot, FileReport, error) {
		file := o.rollouts[index]
		index++
		snapshot, report, version, err := readRollout(path, file.version.size, nil)
		if err != nil {
			return snapshot, report, err
		}
		if version != file.version {
			return snapshot, report, fmt.Errorf("rollout changed after import preparation")
		}
		if snapshot.meta != nil {
			snapshot.meta.RepoPath = file.repoPath
		}
		return snapshot, report, nil
	})
}

func buildGroups(root, owner string, paths []string, read func(string) (rolloutSnapshot, FileReport, error)) ([]Group, []error) {
	var groups []Group
	indexes := map[string]int{}
	var errs []error
	ownerChanged := false
	for _, path := range paths {
		snapshot, report, err := read(path)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", path, err))
			continue
		}
		id := ""
		if snapshot.meta != nil {
			id = snapshot.meta.SessionID
		}
		if id != owner {
			ownerChanged = true
			continue
		}
		rel, _ := filepath.Rel(root, path)
		report.RelativePath = filepath.ToSlash(rel)
		if snapshot.meta == nil || (snapshot.state.JSONLPath == "" && report.Failures.Count > 0 && !report.AwaitingTail) {
			g := Group{Files: 1, Reports: []FileReport{report}}
			if snapshot.meta != nil {
				g.Session.SessionID = snapshot.meta.SessionID
			}
			groups = append(groups, g)
			continue
		}
		index, ok := indexes[id]
		if !ok {
			index = len(groups)
			indexes[id] = index
			groups = append(groups, Group{Session: *snapshot.meta})
		}
		g := &groups[index]
		g.Files++
		if g.Session.ParentSessionID != snapshot.meta.ParentSessionID {
			g.Err = fmt.Errorf("%s: conflicting explicit parent references", id)
		}
		if snapshot.state.JSONLPath != "" {
			g.States = append(g.States, snapshot.state)
		} else if !report.AwaitingTail {
			g.EmptyPaths = append(g.EmptyPaths, path)
		}
		g.Reports = append(g.Reports, report)
		for _, m := range snapshot.messages {
			m.OriginPath = report.RelativePath
			g.Messages = append(g.Messages, m)
		}
	}
	if len(errs) == 0 && ownerChanged {
		errs = append(errs, fmt.Errorf("%s: rollout ownership changed during import", owner))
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
