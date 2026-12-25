package core

import (
	"testing"
)

func TestListProjectsOrderByInstant(t *testing.T) {
	db := testDB(t)
	for _, session := range []SessionMeta{
		{Source: SourceClaudeCode, SessionID: "repo-a-early-utc-offset", RepoPath: "/instant/RepoA", StartedAt: "2026-03-28T10:00:00+02:00"},
		{Source: SourceClaudeCode, SessionID: "repo-a-latest-utc-offset", RepoPath: "/instant/RepoA", StartedAt: "2026-03-28T11:00:00+02:00"},
		{Source: SourceClaudeCode, SessionID: "repo-b", RepoPath: "/instant/RepoB", StartedAt: "2026-03-28T08:30:00Z"},
		{Source: SourceClaudeCode, SessionID: "repo-c-fractional-second", RepoPath: "/instant/RepoC", StartedAt: "2026-03-28T08:00:00.5Z"},
		{Source: SourceClaudeCode, SessionID: "repo-d", RepoPath: "/instant/RepoD", StartedAt: "2026-03-28T09:30:00Z"},
	} {
		must(t, db.UpsertSession(testInput(t, db, session.Source), session, "2026-03-28T15:00:00Z"))
	}

	projects, err := db.ListProjects(SessionFilter{})
	if err != nil {
		t.Fatalf("ListProjects: %v", err)
	}
	wantProjects := []string{"/instant/RepoD", "/instant/RepoA", "/instant/RepoB", "/instant/RepoC"}
	if len(projects) != len(wantProjects) {
		t.Fatalf("ListProjects rows = %d, want %d", len(projects), len(wantProjects))
	}
	for i, repo := range wantProjects {
		if projects[i].RepoPath != repo {
			t.Errorf("ListProjects[%d].RepoPath = %q, want %q", i, projects[i].RepoPath, repo)
		}
	}
	if projects[1].SessionCount != 2 {
		t.Errorf("RepoA SessionCount = %d, want 2", projects[1].SessionCount)
	}
}

func TestTimeFilters_CompareVariableFractionalSecondsAsInstants(t *testing.T) {
	db := testDB(t)
	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "fractional", RepoPath: "/project/fractional", StartedAt: "2026-03-28T14:10:45.123Z"}, "2026-03-28T15:00:00Z"))

	for _, filter := range []struct {
		name   string
		filter SessionFilter
		want   int
	}{
		{"until later fraction includes", SessionFilter{Until: "2026-03-28T14:10:45.1235Z"}, 1},
		{"since later fraction excludes", SessionFilter{Since: "2026-03-28T14:10:45.1235Z"}, 0},
		{"since equal includes", SessionFilter{Since: "2026-03-28T14:10:45.123Z"}, 1},
		{"until equal excludes", SessionFilter{Until: "2026-03-28T14:10:45.123Z"}, 0},
	} {
		t.Run(filter.name, func(t *testing.T) {
			projects, err := db.ListProjects(filter.filter)
			if err != nil {
				t.Fatalf("ListProjects: %v", err)
			}
			if len(projects) != filter.want {
				t.Fatalf("ListProjects rows = %d, want %d", len(projects), filter.want)
			}
		})
	}
}

func TestListProjects_SinceAndUntilFilter(t *testing.T) {
	db := testDB(t)

	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s1", RepoPath: "/Users/test/old", StartedAt: "2026-03-28T08:00:00Z"}, "2026-03-28T15:00:00Z"))
	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s2", RepoPath: "/Users/test/mid", StartedAt: "2026-03-28T12:00:00Z"}, "2026-03-28T15:00:00Z"))
	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s3", RepoPath: "/Users/test/new", StartedAt: "2026-03-28T16:00:00Z"}, "2026-03-28T15:00:00Z"))

	rows, err := db.ListProjects(SessionFilter{Since: "2026-03-28T10:00:00.000Z", Until: "2026-03-28T14:00:00.000Z"})
	if err != nil {
		t.Fatalf("ListProjects failed: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0].RepoPath != "/Users/test/mid" {
		t.Errorf("expected /Users/test/mid, got %s", rows[0].RepoPath)
	}
}

func TestListProjects_EmptyRepoPathGroup(t *testing.T) {
	db := testDB(t)

	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{
		Source:    SourceClaudeCode,
		SessionID: "s1",
		StartedAt: "2026-03-28T10:00:00Z",
	}, "2026-03-28T15:00:00Z"))
	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{
		Source:    SourceClaudeCode,
		SessionID: "s2",
		StartedAt: "2026-03-28T11:00:00Z",
	}, "2026-03-28T15:00:00Z"))

	rows, err := db.ListProjects(SessionFilter{})
	if err != nil {
		t.Fatalf("ListProjects failed: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("expected 1 row, got %d", len(rows))
	}
	if rows[0].RepoPath != "" {
		t.Errorf("RepoPath: got %q, want empty", rows[0].RepoPath)
	}
	if rows[0].SessionCount != 2 {
		t.Errorf("SessionCount: got %d, want 2", rows[0].SessionCount)
	}
}

func TestListProjects_NullStartedAt(t *testing.T) {
	db := testDB(t)

	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s1", RepoPath: "/Users/test/normal", StartedAt: "2026-03-28T10:00:00Z"}, "2026-03-28T15:00:00Z"))

	must(t, db.UpsertSession(testInput(t, db, SourceClaudeCode), SessionMeta{Source: SourceClaudeCode, SessionID: "s2", RepoPath: "/Users/test/titleonly"}, "2026-03-28T15:00:00Z"))

	rows, err := db.ListProjects(SessionFilter{})
	if err != nil {
		t.Fatalf("ListProjects failed: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[0].RepoPath != "/Users/test/normal" {
		t.Errorf("first row: got %s, want /Users/test/normal", rows[0].RepoPath)
	}
	if rows[1].RepoPath != "/Users/test/titleonly" {
		t.Errorf("second row: got %s, want /Users/test/titleonly", rows[1].RepoPath)
	}

	for _, filter := range []SessionFilter{{Since: "2026-03-28T00:00:00.000Z"}, {Until: "2026-03-29T00:00:00.000Z"}} {
		rows, err = db.ListProjects(filter)
		if err != nil {
			t.Fatalf("ListProjects(%+v): %v", filter, err)
		}
		if len(rows) != 1 || rows[0].RepoPath != "/Users/test/normal" {
			t.Errorf("ListProjects(%+v) = %+v, want only the project with a known start", filter, rows)
		}
	}
}
