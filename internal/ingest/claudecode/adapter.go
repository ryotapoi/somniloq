package claudecode

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type Adapter struct {
	resolveRepoPath ingest.RepoResolver
}

func NewAdapter(resolveRepoPath ingest.RepoResolver) Adapter {
	return Adapter{resolveRepoPath: resolveRepoPath}
}

type LogFile struct {
	Path       string
	originPath string
	rootID     string
	agentID    string
}

func (a Adapter) ScanFiles(projectsDir string) ([]LogFile, []error) {
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, []error{fmt.Errorf("scan %s: %w", projectsDir, err)}
	}

	var files []LogFile
	addFile := func(relative, rootID, agentID string) {
		files = append(files, LogFile{
			Path:       filepath.Join(projectsDir, relative),
			originPath: filepath.ToSlash(relative),
			rootID:     rootID,
			agentID:    agentID,
		})
	}
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		projDir := entry.Name()
		subPath := filepath.Join(projectsDir, projDir)
		subEntries, err := os.ReadDir(subPath)
		if err != nil {
			errs = append(errs, fmt.Errorf("scan %s: %w", subPath, err))
			continue
		}
		for _, se := range subEntries {
			if se.IsDir() {
				agentsRelative := filepath.Join(projDir, se.Name(), "subagents")
				agents := filepath.Join(projectsDir, agentsRelative)
				info, err := os.Lstat(agents)
				var entries []os.DirEntry
				if err == nil {
					if info.Mode()&os.ModeSymlink != 0 {
						continue
					}
					entries, err = os.ReadDir(agents)
				}
				if err != nil {
					if !errors.Is(err, os.ErrNotExist) {
						errs = append(errs, fmt.Errorf("scan %s: %w", agents, err))
					}
					continue
				}
				for _, e := range entries {
					if !e.Type().IsRegular() {
						continue
					}
					base, jsonl := strings.CutSuffix(e.Name(), ".jsonl")
					agentID, agent := strings.CutPrefix(base, "agent-")
					if jsonl && agent {
						addFile(filepath.Join(agentsRelative, e.Name()), se.Name(), agentID)
					}
				}
				continue
			}
			if rootID, jsonl := strings.CutSuffix(se.Name(), ".jsonl"); jsonl && se.Type().IsRegular() {
				addFile(filepath.Join(projDir, se.Name()), rootID, "")
			}
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, errs
}
