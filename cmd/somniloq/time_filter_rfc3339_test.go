package main

import (
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ryotapoi/somniloq/internal/core"
)

const (
	rfc3339UTC    = "2026-03-28T10:00:37.123Z"
	rfc3339Offset = "2026-03-28T19:00:37.123+09:00"
	laterUTC      = "2026-03-28T10:00:37.1235Z"
)

func newRFC3339FilterDB(t *testing.T, timestamp string) *fixtureDB {
	t.Helper()
	db := newFixtureDB(t)
	if err := db.insertSession(testInputID(t, db,
		core.SourceClaudeCode), core.SessionMeta{
		Source:    core.SourceClaudeCode,
		SessionID: "rfc3339-session",
		RepoPath:  "/Users/test/rfc3339",
		StartedAt: timestamp,
	}, timestamp); err != nil {
		t.Fatalf("UpsertSession: %v", err)
	}
	if err := db.insertMessage(testInputID(t, db,
		core.SourceClaudeCode), core.NormalizedMessage{
		Source:    core.SourceClaudeCode,
		UUID:      "rfc3339-message",
		SessionID: "rfc3339-session",
		Role:      "user",
		Content:   "rfc3339 needle",
		Timestamp: timestamp,
	}); err != nil {
		t.Fatalf("InsertMessage: %v", err)
	}
	return db
}

func TestProjectsFiltersByInstant(t *testing.T) {
	for _, tt := range []struct {
		flag, value string
		want        bool
	}{
		{"--since", rfc3339Offset, true},
		{"--since", laterUTC, false},
		{"--until", rfc3339Offset, false},
		{"--until", laterUTC, true},
	} {
		var out, errOut bytes.Buffer
		code, err := projectsCmd([]string{tt.flag, tt.value}, staticDB(newRFC3339FilterDB(t, rfc3339UTC)), config{}, &out, &errOut)
		if err != nil || code != 0 || (out.Len() > 0) != tt.want {
			t.Errorf("%s %s = %d, %v, %q", tt.flag, tt.value, code, err, out.String())
		}
	}
}

func timeFilterHasResults(t *testing.T, command string, out *bytes.Buffer) bool {
	t.Helper()
	if command == "projects" {
		return out.Len() > 0
	}
	first := strings.SplitN(out.String(), "\n", 2)[0]
	var metadata struct {
		Total int `json:"total"`
	}
	if err := json.Unmarshal([]byte(strings.TrimPrefix(first, "# page\t")), &metadata); err != nil {
		t.Fatal(err, out.String())
	}
	return metadata.Total > 0
}

func TestSearchTimeFiltersAcrossUTCYearBoundary(t *testing.T) {
	const timestamp = "9999-12-31T23:30:00-02:00"
	const boundary = "9999-12-31T23:59:59Z"

	for _, search := range []struct {
		name string
		args []string
	}{
		{name: "list without pattern"},
		{name: "list with pattern", args: []string{"needle"}},
		{name: "detail", args: []string{"--session", fixtureREF(core.SourceClaudeCode, "rfc3339-session"), "needle"}},
	} {
		for _, bound := range []struct {
			flag       string
			wantResult bool
		}{
			{flag: "--since", wantResult: true},
			{flag: "--until", wantResult: false},
		} {
			t.Run(search.name+"/"+bound.flag, func(t *testing.T) {
				var out, diag bytes.Buffer
				args := append([]string{bound.flag, boundary}, search.args...)
				code, err := searchCmd(args, staticDB(newRFC3339FilterDB(t, timestamp)), config{}, &out, &diag)
				if code != 0 || err != nil || diag.Len() != 0 {
					t.Fatalf("exit %d, err %v, stderr %q, want success", code, err, diag.String())
				}
				if got := timeFilterHasResults(t, "search", &out); got != bound.wantResult {
					t.Fatalf("has result = %v, want %v: %s", got, bound.wantResult, out.String())
				}
			})
		}
	}
}

func TestTimeFilterUTCYearRange(t *testing.T) {
	oldLocal := time.Local
	t.Cleanup(func() { time.Local = oldLocal })

	tests := []struct {
		name       string
		zone       *time.Location
		args       []string
		wantError  bool
		searchOnly bool
	}{
		{name: "upper date overflows", zone: time.UTC, args: []string{"--until", "9999-12-31"}, wantError: true},
		{name: "upper offset overflows", zone: time.UTC, args: []string{"--until", "9999-12-31T23:00:00-01:00"}, wantError: true},
		{name: "lower offset underflows", zone: time.UTC, args: []string{"--since", "0000-01-01T00:59:59+01:00"}, wantError: true},
		{name: "lower local date underflows", zone: time.FixedZone("UTC+1", 3600), args: []string{"--since", "0000-01-01"}, wantError: true},
		{name: "UTC year edges", zone: time.UTC, args: []string{"--since", "0000-01-01T00:00:00Z", "--until", "9999-12-31T23:59:59.999999999Z"}},
		{name: "offsets reach UTC year edges", zone: time.UTC, args: []string{"--since", "0000-01-01T01:00:00+01:00", "--until", "9999-12-31T22:59:59.999999999-01:00"}},
		{name: "following local day still within UTC", zone: time.FixedZone("UTC+1", 3600), args: []string{"--until", "9999-12-31"}},
		{name: "imported-since underflows", zone: time.UTC, args: []string{"--imported-since", "0000-01-01T00:00:00+01:00"}, wantError: true, searchOnly: true},
		{name: "imported-since overflows", zone: time.UTC, args: []string{"--imported-since", "9999-12-31T23:59:59-01:00"}, wantError: true, searchOnly: true},
		{name: "imported-since reaches UTC year zero", zone: time.UTC, args: []string{"--imported-since", "0000-01-01T01:00:00+01:00"}, searchOnly: true},
	}

	for _, command := range []struct {
		name       string
		run        func([]string, func() (*core.ReadDB, error), config, io.Writer, io.Writer) (int, error)
		args       []string
		inputError int
	}{
		{name: "projects", run: projectsCmd, inputError: 1},
		{name: "search list", run: searchCmd, args: []string{"needle"}, inputError: 2},
	} {
		t.Run(command.name, func(t *testing.T) {
			for _, test := range tests {
				if test.searchOnly && command.name == "projects" {
					continue
				}
				t.Run(test.name, func(t *testing.T) {
					time.Local = test.zone
					var out, diag bytes.Buffer
					open := func() (*core.ReadDB, error) { return staticDB(newRFC3339FilterDB(t, rfc3339UTC))() }
					args := slices.Concat(test.args, command.args)
					code, err := command.run(args, open, config{}, &out, &diag)
					if test.wantError {
						if code != command.inputError || err == nil || out.Len() != 0 {
							t.Fatalf("exit %d, err %v, stdout %q, want input error exit %d with empty stdout", code, err, out.String(), command.inputError)
						}
						return
					}
					if code != 0 || err != nil || diag.Len() != 0 {
						t.Fatalf("exit %d, err %v, stderr %q, want success", code, err, diag.String())
					}
					if !timeFilterHasResults(t, command.name, &out) {
						t.Fatalf("expected matching output, got %q", out.String())
					}
				})
			}
		})
	}
}

func TestRFC3339ShowAndImportedSinceBoundaries(t *testing.T) {
	for _, value := range []string{rfc3339Offset, laterUTC} {
		t.Run(value, func(t *testing.T) {
			for _, flag := range []string{"--since", "--until", "--imported-since"} {
				var out, diag bytes.Buffer
				db := newRFC3339FilterDB(t, rfc3339UTC)
				args := []string{flag, value}
				var code int
				var err error
				wantResult := value != laterUTC
				if flag == "--imported-since" {
					code, err = searchCmd(args, staticDB(db), config{}, &out, &diag)
				} else {
					args = append(args, fixtureREF(core.SourceClaudeCode, "rfc3339-session"), "--format", "json")
					code, err = showCmd(args, staticDB(db), config{}, &out, &diag)
					if flag == "--until" {
						wantResult = !wantResult
					}
				}
				if code != 0 || err != nil {
					t.Fatalf("%s: %d %v %s", flag, code, err, diag.String())
				}
				hasResult := false
				if flag == "--imported-since" {
					hasResult = timeFilterHasResults(t, "search", &out)
				} else {
					var page showJSON
					if err := json.Unmarshal(out.Bytes(), &page); err != nil {
						t.Fatal(err)
					}
					hasResult = page.Total > 0
				}
				if hasResult != wantResult {
					t.Fatalf("%s: hasResult=%v want=%v: %s", flag, hasResult, wantResult, out.String())
				}
			}
		})
	}
}
