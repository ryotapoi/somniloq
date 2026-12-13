package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestConfigStagingPatternCannotNameConfigOrDatabase(t *testing.T) {
	for _, tc := range []struct {
		config   string
		database string
	}{
		{"config.toml", "history.db"},
		{".somniloq-config-~123", "history.db"},
		{"config.toml", ".somniloq-config-~456"},
		{".somniloq-config-~123", ".somniloq-config-~~456"},
		{".somniloq-config-~~123", ".somniloq-config-~456"},
		{".somniloq-config-~123", ".somniloq-config-~456"},
	} {
		pattern := configStagingPattern(tc.config, tc.database)
		prefix, suffix := pattern, ""
		if wildcard := strings.LastIndexByte(pattern, '*'); wildcard >= 0 {
			prefix, suffix = pattern[:wildcard], pattern[wildcard+1:]
		}
		for _, name := range []string{tc.config, tc.database} {
			middle, hasPrefix := strings.CutPrefix(name, prefix)
			suffixValue, hasSuffix := strings.CutSuffix(middle, suffix)
			random, err := strconv.ParseUint(suffixValue, 10, 32)
			if hasPrefix && hasSuffix && err == nil && strconv.FormatUint(random, 10) == suffixValue {
				t.Errorf("staging pattern %q can generate %q with random suffix %q; staging must never occupy either the config or database destination", pattern, name, suffixValue)
			}
		}
	}
}

func TestConfigInitPublishesOnlyConfigWithTildeInName(t *testing.T) {
	dir := canonicalTestPath(t, t.TempDir())
	destination := filepath.Join(dir, ".somniloq-config-~123")
	const database = ".somniloq-config-~~456"
	code, stdout, stderr := runSomniloqMain(t, t.TempDir(), "config", "init", "--output", destination, "--db", database)
	if code != 0 || stderr != "" || stdout != destination+"\n" {
		t.Fatalf("config init: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	cfg, err := loadConfig(destination)
	if err != nil || cfg.DB != filepath.Join(dir, database) {
		t.Fatalf("published config db = %q, error %v", cfg.DB, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 || entries[0].Name() != filepath.Base(destination) {
		t.Fatalf("config init left entries %v, error %v; want only %s", entries, err, destination)
	}
}

func TestDefaultCommandsIgnoreLegacyJSONConfig(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".somniloq")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	legacyPath := filepath.Join(dir, "config.json")
	legacy := []byte(`{"dayBoundary":"04:00","projectAliases":{"new-repo":["old-repo"]}}` + "\n")
	if err := os.WriteFile(legacyPath, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"import"}, {"search"}, {"projects"}, {"show", "unused"}} {
		t.Run(args[0], func(t *testing.T) {
			code, stdout, stderr := runSomniloqMain(t, home, args...)
			if code != 2 || stdout != "" {
				t.Fatalf("%v: exit %d, stdout %q, stderr %q; want exit 2 and empty stdout", args, code, stdout, stderr)
			}
			got, err := os.ReadFile(legacyPath)
			if err != nil || !bytes.Equal(got, legacy) {
				t.Fatalf("legacy JSON = %q, error %v; want unchanged %q", got, err, legacy)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 1 || entries[0].Name() != "config.json" {
				t.Fatalf("config directory entries = %v, error %v; want only legacy JSON", entries, err)
			}
		})
	}
}

func TestResolveDayBoundary_FlagOverridesConfig(t *testing.T) {
	got, err := resolveDayBoundary("05:30", config{DayBoundary: "04:00"})
	if err != nil {
		t.Fatalf("resolveDayBoundary: %v", err)
	}
	if got.offset.String() != "5h30m0s" {
		t.Errorf("offset = %v, want 5h30m0s", got.offset)
	}
}

func TestSearchProjects(t *testing.T) {
	aliasPath := filepath.Join(t.TempDir(), "old-somniloq")
	unaliasedPath := filepath.Join(filepath.Dir(aliasPath), "other")
	cfg := config{ProjectAliases: map[string][]string{
		"somniloq": {"Brimday", aliasPath},
	}}
	group := core.SearchCandidates{
		Projects:     []string{"somniloq", "Brimday"},
		ProjectPaths: []string{aliasPath},
	}

	tests := []struct {
		name    string
		project string
		want    core.SearchCandidates
	}{
		{"empty means no filter", "", core.SearchCandidates{}},
		{"canonical name expands to the group", "somniloq", group},
		{"old name expands to the same group", "Brimday", group},
		{"old path expands to the same group", aliasPath, group},
		{"partial alias passes through", "Brim", core.SearchCandidates{Projects: []string{"Brim"}}},
		{"unaliased name passes through", "other", core.SearchCandidates{Projects: []string{"other"}}},
		{"unaliased path passes through", unaliasedPath, core.SearchCandidates{Projects: []string{unaliasedPath}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := cfg.searchProjects(tt.project); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("searchProjects(%q) = %+v, want %+v", tt.project, got, tt.want)
			}
		})
	}
}

func newProjectAliasDisplayDB(t *testing.T) *fixtureDB {
	t.Helper()
	db := newFixtureDB(t)
	sessions := []core.SessionMeta{
		{Source: core.SourceClaudeCode, SessionID: "new-1", RepoPath: "/Users/test/somniloq", StartedAt: "2026-03-29T10:00:00Z"},
		{Source: core.SourceClaudeCode, SessionID: "old-1", RepoPath: "/Users/test/Brimday", StartedAt: "2026-03-28T10:00:00Z"},
		{Source: core.SourceClaudeCode, SessionID: "other-1", RepoPath: "/Users/test/other", StartedAt: "2026-03-27T10:00:00Z"},
	}
	for _, meta := range sessions {
		if err := db.insertSession(testInputID(t, db, meta.Source), meta, "2026-03-29T15:00:00Z"); err != nil {
			t.Fatalf("UpsertSession(%s): %v", meta.SessionID, err)
		}
		if err := db.insertMessage(testInputID(t, db,
			meta.Source), core.NormalizedMessage{
			Source:    meta.Source,
			UUID:      meta.SessionID + "-m1",
			SessionID: meta.SessionID,
			Role:      "user",
			Content:   "alias-hit from " + meta.SessionID,
			Timestamp: meta.StartedAt,
		}); err != nil {
			t.Fatalf("InsertMessage(%s): %v", meta.SessionID, err)
		}
	}
	return db
}

func TestProjectsCmd_ProjectAliasDisplayAggregatesCanonical(t *testing.T) {
	db := newProjectAliasDisplayDB(t)
	cfg := config{ProjectAliases: map[string][]string{
		"somniloq": {"Brimday"},
	}}

	var out, errOut bytes.Buffer
	code, err := projectsCmd(nil, staticDB(db), cfg, &out, &errOut)
	if err != nil {
		t.Fatalf("projectsCmd: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}

	const want = "somniloq\t2\n/Users/test/other\t1\n"
	if got := out.String(); got != want {
		t.Errorf("projects TSV = %q, want alias aggregation and unaliased path %q", got, want)
	}
}

func TestProjectsCmd_ShortDoesNotAggregateUnaliasedBasenameCollisions(t *testing.T) {
	db := newFixtureDB(t)
	for _, meta := range []core.SessionMeta{
		{Source: core.SourceClaudeCode, SessionID: "app-a", RepoPath: "/Users/a/app", StartedAt: "2026-03-29T10:00:00Z"},
		{Source: core.SourceClaudeCode, SessionID: "app-b", RepoPath: "/Users/b/app", StartedAt: "2026-03-28T10:00:00Z"},
	} {
		if err := db.insertSession(testInputID(t, db, meta.Source), meta, "2026-03-29T15:00:00Z"); err != nil {
			t.Fatalf("UpsertSession(%s): %v", meta.SessionID, err)
		}
	}

	var out, errOut bytes.Buffer
	code, err := projectsCmd([]string{"--short"}, staticDB(db), config{}, &out, &errOut)
	if err != nil {
		t.Fatalf("projectsCmd: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}

	if got := strings.Count(out.String(), "app\t1\n"); got != 2 {
		t.Errorf("short output should preserve unaliased basename-collision rows, got count %d:\n%s", got, out.String())
	}
	if strings.Contains(out.String(), "app\t2\n") {
		t.Errorf("short output should not aggregate unaliased basename collisions:\n%s", out.String())
	}
}

func TestSearchCmd_ProjectAliasFilterPreservesRootValue(t *testing.T) {
	db := newProjectAliasDisplayDB(t)
	cfg := config{ProjectAliases: map[string][]string{
		"somniloq": {"Brimday"},
	}}

	var out, errOut bytes.Buffer
	code, err := searchCmd([]string{"--project", "Brimday", "alias-hit"}, staticDB(db), cfg, &out, &errOut)
	if err != nil {
		t.Fatalf("searchCmd: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}

	got := out.String()
	if !strings.Contains(got, fixtureREF(core.SourceClaudeCode, "new-1")) || !strings.Contains(got, fixtureREF(core.SourceClaudeCode, "old-1")) {
		t.Fatalf("search output missing alias sessions:\n%s", got)
	}
	if !strings.Contains(got, "/Users/test/somniloq") || !strings.Contains(got, "/Users/test/Brimday") {
		t.Fatalf("root project values missing: %s", got)
	}

}

func TestSearchList_ProjectAliasExpansion(t *testing.T) {
	db := newFixtureDB(t)
	sessions := []core.SessionMeta{
		{Source: core.SourceClaudeCode, SessionID: "new-1", RepoPath: "/Users/test/somniloq", StartedAt: "2026-03-28T10:00:00Z"},
		{Source: core.SourceClaudeCode, SessionID: "old-1", RepoPath: "/Users/test/Brimday", StartedAt: "2026-03-27T10:00:00Z"},
		{Source: core.SourceClaudeCode, SessionID: "other-1", RepoPath: "/Users/test/other", StartedAt: "2026-03-26T10:00:00Z"},
	}
	for _, meta := range sessions {
		if err := db.insertSession(testInputID(t, db, meta.Source), meta, "2026-03-28T15:00:00Z"); err != nil {
			t.Fatalf("UpsertSession(%s): %v", meta.SessionID, err)
		}
	}

	cfg := config{ProjectAliases: map[string][]string{
		"somniloq": {"Brimday"},
	}}

	var out, errOut bytes.Buffer
	code, err := searchCmd([]string{"--project", "Brimday"}, staticDB(db), cfg, &out, &errOut)
	if err != nil {
		t.Fatalf("searchCmd: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %q)", code, errOut.String())
	}

	got := out.String()
	for _, want := range []string{"new-1", "old-1"} {
		if !strings.Contains(got, fixtureREF(core.SourceClaudeCode, want)) {
			t.Errorf("output missing session %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, fixtureREF(core.SourceClaudeCode, "other-1")) {
		t.Errorf("output should not contain other-1:\n%s", got)
	}
}

func TestProjectAliasLiteralConditionsAcrossCommands(t *testing.T) {
	oldLocal := time.Local
	time.Local = time.FixedZone("UTC-11", -11*60*60)
	defer func() { time.Local = oldLocal }()

	aliases := []string{"new_rate_100%", `old\repo`, "legacy_100%"}
	cfg := config{ProjectAliases: map[string][]string{aliases[0]: aliases[1:]}}
	for _, input := range aliases {
		t.Run(input, func(t *testing.T) {
			for _, command := range []struct {
				name string
				run  func(*fixtureDB, *bytes.Buffer, *bytes.Buffer) (int, error)
			}{
				{"search list", func(db *fixtureDB, out, errOut *bytes.Buffer) (int, error) {
					return searchCmd([]string{"--project", input}, staticDB(db), cfg, out, errOut)
				}},
				{"search", func(db *fixtureDB, out, errOut *bytes.Buffer) (int, error) {
					return searchCmd([]string{"--project", input, "literal alias hit"}, staticDB(db), cfg, out, errOut)
				}},
			} {
				t.Run(command.name, func(t *testing.T) {
					db := newLiteralAliasTestDB(t, aliases)
					var out, errOut bytes.Buffer
					code, err := command.run(db, &out, &errOut)
					if err != nil || code != 0 {
						t.Fatalf("%s = %d, %v (stderr: %q)", command.name, code, err, errOut.String())
					}
					for i := range aliases {
						expected := fixtureREF(core.SourceClaudeCode, fmt.Sprintf("alias-%d", i))
						if !strings.Contains(out.String(), expected) {
							t.Errorf("%s output missing alias-%d:\n%s", command.name, i, out.String())
						}
					}
					if strings.Contains(out.String(), fixtureREF(core.SourceClaudeCode, "false-positive")) {
						t.Errorf("%s output included wildcard false positive:\n%s", command.name, out.String())
					}
				})
			}
		})
	}
}

func newLiteralAliasTestDB(t *testing.T, aliases []string) *fixtureDB {
	t.Helper()
	db := newFixtureDB(t)
	for i, name := range aliases {
		id := fmt.Sprintf("alias-%d", i)
		if err := db.insertSession(testInputID(t, db,
			core.SourceClaudeCode), core.SessionMeta{
			Source: core.SourceClaudeCode, SessionID: id,
			RepoPath: "/Users/test/" + name, StartedAt: "2026-03-28T10:00:00Z",
		}, "2026-03-28T15:00:00Z"); err != nil {
			t.Fatalf("UpsertSession(%s): %v", id, err)
		}
		if err := db.insertMessage(testInputID(t, db,
			core.SourceClaudeCode), core.NormalizedMessage{
			Source: core.SourceClaudeCode, UUID: "message-" + id, SessionID: id,
			Role: "user", Content: "literal alias hit", Timestamp: "2026-03-28T10:00:00Z",
		}); err != nil {
			t.Fatalf("InsertMessage(%s): %v", id, err)
		}
	}
	if err := db.insertSession(testInputID(t, db,
		core.SourceClaudeCode), core.SessionMeta{
		Source: core.SourceClaudeCode, SessionID: "false-positive",
		RepoPath: "/Users/test/newXrateX100anything", StartedAt: "2026-03-28T10:00:00Z",
	}, "2026-03-28T15:00:00Z"); err != nil {
		t.Fatalf("UpsertSession(false-positive): %v", err)
	}
	return db
}

func TestFullPathAliasDisplayAndSearch(t *testing.T) {
	for _, canonical := range []string{"renamed", "/new/renamed"} {
		t.Run(canonical, func(t *testing.T) {
			cfg := config{ProjectAliases: map[string][]string{canonical: {"/Users/test/Brimday", "somniloq"}}}
			newPath := "/Users/test/somniloq"
			if filepath.IsAbs(canonical) {
				newPath = canonical
			}
			makeDB := func() *fixtureDB {
				db := newProjectAliasDisplayDB(t)
				if err := db.exec(`UPDATE sessions SET repo_path=? WHERE input_id=? AND identity=?`,
					newPath, testInputID(t, db, core.SourceClaudeCode), fixtureIdentity("new-1")); err != nil {
					t.Fatal(err)
				}
				return db
			}
			db := makeDB()
			var out, errOut bytes.Buffer
			code, err := projectsCmd(nil, staticDB(db), cfg, &out, &errOut)
			if code != 0 || err != nil || !strings.Contains(out.String(), canonical+"\t2\n") {
				t.Fatalf("projects = %d, %v, %q, stderr %q", code, err, out.String(), errOut.String())
			}
			for _, input := range []string{canonical, "/Users/test/Brimday"} {
				for _, args := range [][]string{
					{"--project", input, "--format", "json"},
					{"--project", input, "--format", "json", "alias-hit"},
					{"--project", input, "--session", fixtureREF(core.SourceClaudeCode, "old-1"), "alias-hit"},
				} {
					out.Reset()
					errOut.Reset()
					code, err := searchCmd(args, staticDB(makeDB()), cfg, &out, &errOut)
					if code != 0 || err != nil || !strings.Contains(out.String(), fixtureREF(core.SourceClaudeCode, "old-1")) {
						t.Fatalf("search %v = %d, %v, %q, stderr %q", args, code, err, out.String(), errOut.String())
					}
					if args[2] == "--format" {
						var page searchGroupJSON
						if err := json.Unmarshal(out.Bytes(), &page); err != nil {
							t.Fatal(err)
						}
						if page.Total != 2 {
							t.Fatalf("total = %d, want 2", page.Total)
						}
						for _, item := range page.Items {
							if item.Project == nil || (*item.Project != "/Users/test/Brimday" && *item.Project != newPath) {
								t.Fatalf("saved root project changed: %+v", item)
							}
						}
					}
				}
			}
		})
	}
}
