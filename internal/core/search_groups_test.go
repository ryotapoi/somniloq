package core

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestSearchGroupsCandidatesAndMetadata(t *testing.T) {
	db := testDB(t)
	inputs := []struct{ key, root, source string }{{"a", "/input/a", "codex"}, {"b", "/input/b", "codex"}, {"c", "/input/c", "claude_code"}, {"d", "/input/d", "cursor_agent"}}
	for i, in := range inputs {
		_, err := db.db.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(?,?,?,?)`, i+1, strings.Repeat(in.key, 64), in.source, in.root)
		must(t, err)
	}
	for _, s := range []struct {
		input                                              int
		source, id, parent, root, project, title, imported string
	}{
		{1, "codex", `["root"]`, "", "", "/parent/App", "root title", "2026-10-05T01:00:00+09:00"},
		{1, "codex", `["child"]`, `["root"]`, "", "/parent/Other", "child title", "2026-10-04T17:00:00Z"},
		{1, "codex", `["orphan"]`, `["missing"]`, "", "/parent/App", "orphan title", "2026-10-04T10:00:00Z"},
		{1, "codex", `["empty"]`, "", "", "", "", "2026-10-04T10:00:00Z"},
		{2, "codex", `["root"]`, "", "", "/parent/App", "other input", "2026-10-04T10:00:00Z"},
		{3, "claude_code", `["root"]`, "", `["root"]`, "/parent/App", "claude root", "2026-10-04T10:00:00Z"},
		{3, "claude_code", `["root","unknown"]`, "", `["root"]`, "/parent/Other", "root-only", "2026-10-04T10:00:00Z"},
		{4, "cursor_agent", `["root"]`, "", "", "/parent/App", "cursor", "2026-10-04T10:00:00Z"},
	} {
		_, err := db.db.Exec(`INSERT INTO sessions(input_id,source,identity,session_id,parent_identity,root_identity,repo_path,custom_title,imported_at,started_at) VALUES(?,?,?,?,?,?,?,?,?,'1999-01-01T00:00:00Z')`, s.input, s.source, s.id, s.id, s.parent, s.root, s.project, s.title, s.imported)
		must(t, err)
	}
	for _, m := range []struct {
		input                      int
		source, id, content, stamp string
	}{
		{1, "codex", `["root"]`, "alpha", "2026-10-01T10:00:00+09:00"}, {1, "codex", `["child"]`, "beta", "2026-10-01T02:00:00Z"}, {1, "codex", `["orphan"]`, "alpha beta", "bad"},
		{2, "codex", `["root"]`, "alpha", "2026-10-01T11:00:00+09:00"}, {3, "claude_code", `["root"]`, "alpha", "2026-10-01T01:00:00Z"}, {3, "claude_code", `["root","unknown"]`, "beta", "2026-10-01T03:00:00Z"}, {4, "cursor_agent", `["root"]`, "alpha", ""},
	} {
		_, err := db.db.Exec(`INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number) VALUES(?,?,?,?,?,'user',?,?,1)`, m.input, m.source, m.id, m.id, m.id, m.content, m.stamp)
		must(t, err)
	}
	query := func(c SearchCandidates, filter SessionFilter, patterns []string, all bool) []SearchGroup {
		t.Helper()
		var matcher *PatternMatcher
		var err error
		if len(patterns) > 0 {
			matcher, err = CompilePatterns(patterns, false)
			must(t, err)
		}
		var items []SearchGroup
		must(t, db.ReadSnapshot(func(s *Snapshot) error { items, err = s.SearchGroups(c, filter, matcher, all, "active"); return err }))
		return items
	}
	items := query(SearchCandidates{}, SessionFilter{}, nil, false)
	if len(items) != 6 {
		t.Fatalf("all groups: %+v", items)
	}
	if items[0].Source != SourceClaudeCode || items[1].REF != IdentityREF(strings.Repeat("a", 64), SourceCodex, `["root"]`) {
		t.Fatal(items)
	}
	if items[2].REF != IdentityREF(strings.Repeat("b", 64), SourceCodex, `["root"]`) {
		t.Fatal("same instant tie must use group key", items)
	}
	root := items[1]
	if root.Project == nil || *root.Project != "/parent/App" || root.Title == nil || *root.Title != "root title" || root.StartedAt == nil || *root.StartedAt != "2026-10-01T10:00:00+09:00" || root.LastAt == nil || *root.LastAt != "2026-10-01T02:00:00Z" || root.ImportedAt == nil || *root.ImportedAt != "2026-10-04T17:00:00Z" || root.MemberCount != 2 {
		t.Fatal(root)
	}
	orphanREF := IdentityREF(strings.Repeat("a", 64), SourceCodex, `["orphan"]`)
	wantOR := []SearchGroup{items[0], root}
	for _, group := range items {
		if group.REF == orphanREF {
			wantOR = append(wantOR, group)
		}
	}
	gotOR := query(SearchCandidates{}, SessionFilter{}, []string{"^alpha beta$", "^beta$"}, false)
	if !reflect.DeepEqual(gotOR, wantOR) {
		t.Fatalf("multi-pattern OR = %+v, want %+v", gotOR, wantOR)
	}
	emptyAND, err := db.SearchGroups(SearchCandidates{}, SessionFilter{}, &PatternMatcher{}, true, SearchTimeActive)
	must(t, err)
	if !reflect.DeepEqual(emptyAND, items) {
		t.Fatalf("empty AND = %+v, want %+v", emptyAND, items)
	}
	items = query(SearchCandidates{Inputs: []string{"/input/a"}}, SessionFilter{}, []string{"^beta$"}, false)
	if len(items) != 1 || !reflect.DeepEqual(items[0].MatchedMembers, root.Members) {
		t.Fatalf("single member hit must keep both eligible members: %+v", items)
	}
	for _, c := range []struct {
		candidate SearchCandidates
		patterns  []string
		all       bool
		want      int
	}{
		{SearchCandidates{}, []string{"alpha", "beta"}, true, 3},
		{SearchCandidates{Projects: []string{"Other"}}, []string{"alpha", "beta"}, true, 0},
		{SearchCandidates{Projects: []string{"Other"}}, []string{"beta"}, false, 2},
		{SearchCandidates{Projects: []string{"parent"}}, nil, false, 0},
		{SearchCandidates{Projects: []string{"app"}}, nil, false, 0},
		{SearchCandidates{Inputs: []string{"/input/a", "/input/b"}, Sources: []Source{SourceCodex}, Projects: []string{"App"}}, nil, false, 3},
	} {
		result := query(c.candidate, SessionFilter{}, c.patterns, c.all)
		if len(result) != c.want {
			t.Fatalf("%+v = %+v", c, result)
		}
		if reflect.DeepEqual(c.patterns, []string{"beta"}) {
			for _, g := range result {
				if g.MemberCount != 2 || len(g.MatchedMembers) != 1 {
					t.Fatal(g)
				}
			}
		}
	}
	items = query(SearchCandidates{Inputs: []string{"/input/a"}}, SessionFilter{}, []string{"alpha", "beta"}, true)
	for _, g := range items {
		if g.MemberCount == 1 {
			if g.Project != nil || g.Title != nil || g.LastAt != nil || len(g.Members) != 1 {
				t.Fatal("missing parent", g)
			}
		}
	}
	items = query(SearchCandidates{}, SessionFilter{Since: "2026-10-01T00:00:00Z"}, nil, false)
	if len(items) != 3 {
		t.Fatal(items)
	}
}

func TestSearchGroupsKeepsNoncanonicalIdentitySeparateByInput(t *testing.T) {
	db := testDB(t)
	const identity = `["shared" ]`
	const missingParent = `["missing"]`
	for _, input := range []struct{ root, body string }{
		{"/input/a", "alpha"},
		{"/input/b", "beta"},
	} {
		inputID, err := db.EnsureInput(Input{Source: SourceCodex, Root: input.root})
		must(t, err)
		_, err = db.db.Exec(`INSERT INTO sessions(input_id,source,identity,session_id,parent_identity,imported_at) VALUES(?,'codex',?,'shared',?,'2026-10-01T00:00:00Z')`, inputID, identity, missingParent)
		must(t, err)
		_, err = db.db.Exec(`INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number) VALUES(?,'codex',?,'shared','one','user',?,'2026-10-01T00:00:00Z',1)`, inputID, identity, input.body)
		must(t, err)
	}

	alpha, err := CompilePatterns([]string{"^alpha$"}, false)
	must(t, err)
	for _, tc := range []struct {
		name    string
		inputs  []string
		matcher *PatternMatcher
		want    string
	}{
		{name: "first input", inputs: []string{"/input/a"}, want: "/input/a"},
		{name: "second input", inputs: []string{"/input/b"}, want: "/input/b"},
		{name: "match across both inputs", inputs: []string{"/input/a", "/input/b"}, matcher: alpha, want: "/input/a"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups, err := db.SearchGroups(SearchCandidates{Inputs: tc.inputs}, SessionFilter{}, tc.matcher, false, SearchTimeActive)
			must(t, err)
			ref := IdentityREF(InputKey(SourceCodex, tc.want), SourceCodex, identity)
			if len(groups) != 1 || groups[0].REF != ref {
				t.Fatalf("groups = %+v, want one group with REF %q", groups, ref)
			}
			group := groups[0]
			if group.Input == nil || *group.Input != tc.want || !reflect.DeepEqual(group.Members, []string{ref}) || !reflect.DeepEqual(group.MatchedMembers, []string{ref}) {
				t.Fatalf("group = %+v, want input %q with sole member and match %q", group, tc.want, ref)
			}
		})
	}
}

func TestSearchGroupsSnapshotConsistentWithWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "saved.db")
	writer, err := OpenDB(path)
	must(t, err)
	defer writer.Close()
	_, err = writer.db.Exec(`PRAGMA journal_mode=WAL`)
	must(t, err)
	reader, err := OpenDBRead(path)
	must(t, err)
	defer reader.Close()
	must(t, reader.ReadSnapshot(func(snapshot *Snapshot) error {
		before, e := snapshot.SearchGroups(SearchCandidates{}, SessionFilter{}, nil, false, "active")
		if e != nil {
			return e
		}
		_, e = writer.db.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(1,'a','codex','/a'); INSERT INTO sessions(input_id,source,session_id,identity,imported_at) VALUES(1,'codex','new','["new"]','2026-10-05T00:00:00Z')`)
		if e != nil {
			return e
		}
		after, e := snapshot.SearchGroups(SearchCandidates{}, SessionFilter{}, nil, false, "active")
		if e != nil {
			return e
		}
		if len(before) != 0 || len(after) != 0 {
			t.Fatalf("snapshot drift: %v %v", before, after)
		}
		return nil
	}))
	must(t, reader.ReadSnapshot(func(snapshot *Snapshot) error {
		after, err := snapshot.SearchGroups(SearchCandidates{}, SessionFilter{}, nil, false, "active")
		if err != nil {
			return err
		}
		if len(after) != 1 {
			t.Fatal(after)
		}
		return nil
	}))
}

func TestSearchGroupsRejectsUnknownTimeMode(t *testing.T) {
	db := testDB(t)
	_, err := db.db.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(1,?,'codex','/fixture');
 INSERT INTO sessions(input_id,source,identity,session_id,imported_at) VALUES(1,'codex','["root"]','root','2026-10-01T00:00:00Z');
 INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number) VALUES(1,'codex','["root"]','root','one','user','body','2026-10-01T00:00:00Z',1)`, strings.Repeat("a", 64))
	must(t, err)
	period := SessionFilter{Since: "2026-10-01T00:00:00Z"}
	noCandidates := SearchCandidates{Projects: []string{"missing"}}
	for _, tc := range []struct {
		name       string
		candidates SearchCandidates
		filter     SessionFilter
	}{
		{name: "with candidates and period", filter: period},
		{name: "with candidates and no period"},
		{name: "without candidates and with period", candidates: noCandidates, filter: period},
		{name: "without candidates or period", candidates: noCandidates},
	} {
		t.Run(tc.name, func(t *testing.T) {
			groups, err := db.SearchGroups(tc.candidates, tc.filter, nil, false, "unknown")
			if err == nil {
				t.Fatalf("unknown time mode succeeded with %d groups", len(groups))
			}
		})
	}
}

func TestSearchGroupsActivityModesAndImportCandidates(t *testing.T) {
	db := testDB(t)
	key := strings.Repeat("e", 64)
	_, err := db.db.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(1,?,'codex','/fixture')`, key)
	must(t, err)
	for _, s := range []struct{ id, parent, project, imported string }{
		{"root", "", "/work/Parent", "2026-10-01T00:00:00Z"},
		{"child", "root", "/work/Child", "2026-10-02T00:00:00.000000001Z"},
		{"grand", "child", "/work/Child", "2026-10-02T09:00:00.000000001+09:00"},
		{"unknown", "", "/work/Child", "bad"}, {"empty", "", "/work/Child", "2026-10-02T00:00:00Z"},
	} {
		identity := `["` + s.id + `"]`
		parent := ""
		if s.parent != "" {
			parent = `["` + s.parent + `"]`
		}
		_, err = db.db.Exec(`INSERT INTO sessions(input_id,source,identity,session_id,parent_identity,repo_path,imported_at) VALUES(1,'codex',?,?,?,?,?)`, identity, s.id, parent, s.project, s.imported)
		must(t, err)
	}
	for i, m := range []struct{ id, content, stamp string }{
		{"root", "alpha", "2026-10-01T09:00:00+09:00"},
		{"child", "beta", "2026-10-03T00:00:00.000000001Z"},
		{"child", "unknown needle", ""},
		{"grand", "gamma", "2026-10-05T00:00:00Z"},
		{"unknown", "alpha beta", "bad"},
	} {
		identity := `["` + m.id + `"]`
		_, err = db.db.Exec(`INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number) VALUES(1,'codex',?,?,?,'user',?,?,?)`, identity, m.id, fmt.Sprint(i), m.content, m.stamp, i+1)
		must(t, err)
	}
	_, err = db.db.Exec(`INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number,membership)
 VALUES (1,'codex','["child"]','child','context','user','context only','2026-10-02T00:00:00Z',6,'context')`)
	must(t, err)
	for _, c := range []struct {
		name, since, until string
		mode               SearchTimeMode
		candidates         SearchCandidates
		patterns           []string
		all                bool
		want               int
		matched            []string
	}{
		{name: "unbounded retains empty and unknown", mode: SearchTimeActive, want: 3},
		{name: "active gap", mode: SearchTimeActive, since: "2026-10-02T00:00:00Z", until: "2026-10-03T00:00:00Z", want: 0},
		{name: "overlap gap", mode: SearchTimeOverlap, since: "2026-10-02T00:00:00Z", until: "2026-10-03T00:00:00Z", want: 1},
		{name: "started lower included", mode: SearchTimeStarted, since: "2026-10-01T00:00:00Z", until: "2026-10-02T00:00:00Z", want: 1},
		{name: "started upper excluded", mode: SearchTimeStarted, until: "2026-10-01T00:00:00Z", want: 0},
		{name: "last grandchild lower included", mode: SearchTimeLast, since: "2026-10-05T00:00:00Z", want: 1},
		{name: "last upper excluded", mode: SearchTimeLast, until: "2026-10-05T00:00:00Z", want: 0},
		{name: "active nanos excluded", mode: SearchTimeActive, since: "2026-10-03T00:00:00Z", until: "2026-10-03T00:00:00.000000001Z", want: 0},
		{name: "active nanos included", mode: SearchTimeActive, since: "2026-10-03T00:00:00.000000001Z", until: "2026-10-03T00:00:00.000000002Z", want: 1},
		{name: "active keeps all candidates in surviving group", mode: SearchTimeActive, until: "2026-10-03T00:00:00.000000002Z", candidates: SearchCandidates{Projects: []string{"Child"}}, want: 1, matched: []string{"child", "grand"}},
		{name: "active AND outside period", mode: SearchTimeActive, since: "2026-10-03T00:00:00Z", patterns: []string{"alpha", "beta"}, all: true, want: 0},
		{name: "started AND across members", mode: SearchTimeStarted, until: "2026-10-02T00:00:00Z", patterns: []string{"alpha", "beta"}, all: true, want: 1},
		{name: "nonactive unknown body", mode: SearchTimeOverlap, since: "2026-10-02T00:00:00Z", patterns: []string{"unknown needle"}, want: 1},
		{name: "active unknown body", mode: SearchTimeActive, since: "2026-10-02T00:00:00Z", patterns: []string{"unknown needle"}, want: 0},
		{name: "child only project uses whole dates", mode: SearchTimeStarted, until: "2026-10-02T00:00:00Z", candidates: SearchCandidates{Projects: []string{"Child"}}, want: 1, matched: []string{"child", "grand"}},
		{name: "parent only project uses descendant last time", mode: SearchTimeLast, since: "2026-10-05T00:00:00Z", candidates: SearchCandidates{Projects: []string{"Parent"}}, want: 1, matched: []string{"root"}},
		{name: "parent only project uses descendant time for overlap", mode: SearchTimeOverlap, since: "2026-10-05T00:00:00Z", candidates: SearchCandidates{Projects: []string{"Parent"}}, want: 1, matched: []string{"root"}},
		{name: "parent only active excludes descendant activity", mode: SearchTimeActive, since: "2026-10-05T00:00:00Z", candidates: SearchCandidates{Projects: []string{"Parent"}}, want: 0},
		{name: "parent only patterns exclude descendant bodies", mode: SearchTimeLast, since: "2026-10-05T00:00:00Z", candidates: SearchCandidates{Projects: []string{"Parent"}}, patterns: []string{"gamma"}, want: 0},
		{name: "import boundary child only", mode: SearchTimeActive, candidates: SearchCandidates{ImportedSince: "2026-10-02T00:00:00.000000001Z"}, want: 1, matched: []string{"child", "grand"}},
		{name: "import excludes parent AND", mode: SearchTimeActive, candidates: SearchCandidates{ImportedSince: "2026-10-02T00:00:00.000000001Z"}, patterns: []string{"alpha", "beta"}, all: true, want: 0},
		{name: "import and project intersect", mode: SearchTimeActive, candidates: SearchCandidates{ImportedSince: "2026-10-02T00:00:00.000000001Z", Projects: []string{"Parent"}}, want: 0},
		{name: "import boundary and later in project", mode: SearchTimeActive, candidates: SearchCandidates{ImportedSince: "2026-10-02T00:00:00Z", Projects: []string{"Child"}}, want: 2},
		{name: "overlap lower touching", mode: SearchTimeOverlap, since: "2026-10-05T00:00:00Z", want: 1},
		{name: "overlap upper touching", mode: SearchTimeOverlap, until: "2026-10-01T00:00:00Z", want: 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var matcher *PatternMatcher
			if len(c.patterns) > 0 {
				matcher, err = CompilePatterns(c.patterns, false)
				must(t, err)
			}
			items, e := db.SearchGroups(c.candidates, SessionFilter{Since: c.since, Until: c.until}, matcher, c.all, c.mode)
			must(t, e)
			if len(items) != c.want {
				t.Fatalf("got %+v, want %d groups", items, c.want)
			}
			if len(items) == 1 {
				g := items[0]
				if g.MemberCount != 3 || g.StartedAt == nil || *g.StartedAt != "2026-10-01T09:00:00+09:00" || g.LastAt == nil || *g.LastAt != "2026-10-05T00:00:00Z" || g.ImportedAt == nil || *g.ImportedAt != "2026-10-02T00:00:00.000000001Z" {
					t.Fatal(g)
				}
				if c.matched != nil {
					wantMatched := make([]string, 0, len(c.matched))
					for _, name := range c.matched {
						wantMatched = append(wantMatched, RootREF(key, SourceCodex, name))
					}
					if !reflect.DeepEqual(g.MatchedMembers, wantMatched) {
						t.Fatalf("matched members = %v, want %v", g.MatchedMembers, wantMatched)
					}
				}
			}
		})
	}
}

func TestSearchCandidatesProjectPaths(t *testing.T) {
	for _, tc := range []struct {
		name string
		c    SearchCandidates
		path string
		want bool
	}{
		{"full path literal", SearchCandidates{ProjectPaths: []string{"/old/rate_100%"}}, "/old/rate_100%", true},
		{"same basename elsewhere", SearchCandidates{ProjectPaths: []string{"/old/rate_100%"}}, "/other/rate_100%", false},
		{"prefix", SearchCandidates{ProjectPaths: []string{"/old/repo"}}, "/old/repository", false},
		{"suffix", SearchCandidates{ProjectPaths: []string{"/old/repo"}}, "/prefix/old/repo", false},
		{"case sensitive", SearchCandidates{ProjectPaths: []string{"/old/Repo"}}, "/old/repo", false},
		{"basename alternative", SearchCandidates{Projects: []string{"new"}, ProjectPaths: []string{"/old/repo"}}, "/else/new-repo", true},
		{"ordinary substring", SearchCandidates{Projects: []string{"repo"}}, "/else/my-repo", true},
		{"unaliased path stays substring", SearchCandidates{Projects: []string{"/old/repo"}}, "/old/repo", false},
		{"empty saved path", SearchCandidates{ProjectPaths: []string{"/old/repo"}}, "", false},
		{"empty saved path has no basename", SearchCandidates{Projects: []string{"."}}, "", false},
		{"any of several projects", SearchCandidates{Projects: []string{"somniloq", "Brimday"}}, "/work/Brimday", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.c.accepts(searchOwner{project: &tc.path}); got != tc.want {
				t.Fatalf("accepts(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestSearchCandidatesProjectLiteralMetacharacters(t *testing.T) {
	paths := []string{"/work/rate_100%", `/work/path\segment`, `/work/mix%_\`, "/work/rateX100anything", "/work/rateX100%"}
	for _, tc := range []struct{ project, want string }{
		{"rate_100%", "/work/rate_100%"},
		{`path\segment`, `/work/path\segment`},
		{`mix%_\`, `/work/mix%_\`},
	} {
		t.Run(tc.project, func(t *testing.T) {
			for _, path := range paths {
				got := SearchCandidates{Projects: []string{tc.project}}.accepts(searchOwner{project: &path})
				if got != (path == tc.want) {
					t.Errorf("project %q accepts %q = %t", tc.project, path, got)
				}
			}
		})
	}
}

func TestSearchGroupsPeriodWithoutPatternsDoesNotReadContent(t *testing.T) {
	db := testDB(t)
	_, err := db.db.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(1,?,'codex','/fixture');
 INSERT INTO sessions(input_id,source,identity,session_id,imported_at) VALUES(1,'codex','["root"]','root','2026-10-01T00:00:00Z');
 INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number) VALUES(1,'codex','["root"]','root','one','user','body','2026-10-01T00:00:00Z',1)`, strings.Repeat("a", 64))
	must(t, err)
	rows, err := db.db.Query(`SELECT * FROM messages LIMIT 0`)
	must(t, err)
	columns, err := rows.Columns()
	must(t, err)
	must(t, rows.Close())
	for i, column := range columns {
		if column == "content" {
			columns[i] = `json_extract('invalid json','$') AS content`
		}
	}
	_, err = db.db.Exec(`ALTER TABLE messages RENAME TO stored_messages;
 CREATE VIEW messages AS SELECT ` + strings.Join(columns, ",") + ` FROM stored_messages`)
	must(t, err)
	filter := SessionFilter{Since: "2026-10-01T00:00:00Z", Until: "2026-10-02T00:00:00Z"}
	for _, mode := range []SearchTimeMode{SearchTimeStarted, SearchTimeLast, SearchTimeOverlap, SearchTimeActive} {
		t.Run(string(mode), func(t *testing.T) {
			var groups []SearchGroup
			must(t, db.ReadSnapshot(func(snapshot *Snapshot) error {
				groups, err = snapshot.SearchGroups(SearchCandidates{}, filter, nil, false, mode)
				return err
			}))
			if len(groups) != 1 || groups[0].MemberCount != 1 || groups[0].StartedAt == nil || *groups[0].StartedAt != filter.Since {
				t.Fatalf("metadata search: %+v", groups)
			}
		})
	}
	matcher, err := CompilePatterns([]string{"body"}, false)
	must(t, err)
	if err := db.ReadSnapshot(func(snapshot *Snapshot) error {
		_, err := snapshot.SearchGroups(SearchCandidates{}, filter, matcher, false, "active")
		return err
	}); err == nil {
		t.Fatal("pattern search did not evaluate the invalid content expression")
	}
}

func TestSearchGroupsPeriodReadsOnlySurvivingCandidateBodies(t *testing.T) {
	db := testDB(t)
	key := strings.Repeat("a", 64)
	_, err := db.db.Exec(`INSERT INTO inputs(id,input_key,source,root) VALUES(1,?,'codex','/fixture');
 INSERT INTO sessions(input_id,source,identity,session_id,parent_identity,repo_path,imported_at) VALUES
   (1,'codex','["root"]','root','','/work/Parent','2026-10-06T00:00:00Z'),
   (1,'codex','["child"]','child','["root"]','/work/Picked','2026-10-06T00:00:00Z'),
   (1,'codex','["old"]','old','','/work/Picked','2026-10-06T00:00:00Z');
 INSERT INTO messages(input_id,source,identity,session_id,uuid,role,content,timestamp,number) VALUES
   (1,'codex','["root"]','root','first','user','body','2026-10-01T00:00:00Z',1),
   (1,'codex','["root"]','root','last','user','body','2026-10-05T00:00:00Z',2),
   (1,'codex','["child"]','child','dated','user','alpha','2026-10-02T00:00:00Z',1),
   (1,'codex','["child"]','child','unknown','user','beta','',2),
   (1,'codex','["old"]','old','old','user','alpha beta','2016-10-01T00:00:00Z',1)`, key)
	must(t, err)
	rows, err := db.db.Query(`SELECT * FROM messages LIMIT 0`)
	must(t, err)
	columns, err := rows.Columns()
	must(t, err)
	must(t, rows.Close())
	for i, column := range columns {
		if column == "content" {
			columns[i] = `CASE WHEN session_id='child' THEN content ELSE json_extract('invalid json','$') END AS content`
		}
	}
	_, err = db.db.Exec(`ALTER TABLE messages RENAME TO stored_messages;
 CREATE VIEW messages AS SELECT ` + strings.Join(columns, ",") + ` FROM stored_messages`)
	must(t, err)

	candidates := SearchCandidates{Projects: []string{"Picked"}}
	matcher, err := CompilePatterns([]string{"alpha", "beta"}, false)
	must(t, err)
	root := RootREF(key, SourceCodex, "root")
	child := RootREF(key, SourceCodex, "child")
	for _, tc := range []struct {
		mode         SearchTimeMode
		since, until string
	}{
		{SearchTimeStarted, "2026-10-01T00:00:00Z", "2026-10-02T00:00:00Z"},
		{SearchTimeLast, "2026-10-05T00:00:00Z", "2026-10-06T00:00:00Z"},
		{SearchTimeOverlap, "2026-10-03T00:00:00Z", "2026-10-04T00:00:00Z"},
	} {
		t.Run(string(tc.mode), func(t *testing.T) {
			filter := SessionFilter{Since: tc.since, Until: tc.until}
			var groups []SearchGroup
			must(t, db.ReadSnapshot(func(snapshot *Snapshot) error {
				var err error
				groups, err = snapshot.SearchGroups(candidates, filter, matcher, true, tc.mode)
				return err
			}))
			if len(groups) != 1 || groups[0].REF != root ||
				!reflect.DeepEqual(groups[0].Members, []string{child, root}) ||
				!reflect.DeepEqual(groups[0].MatchedMembers, []string{child}) {
				t.Fatalf("search groups: %+v", groups)
			}
		})
	}
}
