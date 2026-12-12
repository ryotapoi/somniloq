package core

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCanonicalPath_ResolvesExistingParentAndHome(t *testing.T) {
	base := testTempDir(t)
	real := filepath.Join(base, "real")
	must(t, os.Mkdir(real, 0700))
	must(t, os.Symlink(real, filepath.Join(base, "alias")))
	for _, path := range []string{"alias/missing/tail", "alias/./missing/tail", filepath.Join(base, "alias", "missing", "tail")} {
		got, err := CanonicalPath(path, base)
		must(t, err)
		if want := filepath.Join(real, "missing", "tail"); got != want {
			t.Fatalf("%q = %q, want %q", path, got, want)
		}
	}
	t.Setenv("HOME", real)
	for _, tc := range []struct{ path, want string }{{"~", real}, {"~/tail", filepath.Join(real, "tail")}, {"~other", filepath.Join(base, "~other")}, {"mid~", filepath.Join(base, "mid~")}} {
		got, err := CanonicalPath(tc.path, base)
		must(t, err)
		if got != tc.want {
			t.Fatalf("%q = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestRootREF_StrictCanonicalIdentity(t *testing.T) {
	key := InputKey(SourceCodex, "/root")
	id := "session<&>日本語"
	ref := RootREF(key, SourceCodex, id)
	k, source, got, err := parseREF(ref)
	must(t, err)
	if k != key || source != SourceCodex || got != rootIdentity(id) {
		t.Fatalf("parsed %q %q %q", k, source, got)
	}
	body, err := base64.RawURLEncoding.DecodeString(strings.Split(ref, ":")[3])
	must(t, err)
	if string(body) != `["session<&>日本語"]` {
		t.Fatalf("identity = %s", body)
	}
	prefix := "slq1:" + key + ":codex:"
	for _, invalid := range []string{id, ref[:20], strings.Replace(ref, "slq1:", "slq2:", 1), strings.Replace(ref, ":codex:", ":other:", 1), strings.Replace(ref, key, strings.ToUpper(key), 1), ref + "=", prefix + base64.RawURLEncoding.EncodeToString([]byte(`[ "session" ]`)), prefix + base64.RawURLEncoding.EncodeToString([]byte(`[""]`)), prefix + base64.RawURLEncoding.EncodeToString([]byte(`["parent","child"]`))} {
		if _, _, _, err := parseREF(invalid); err == nil {
			t.Fatalf("accepted invalid REF %q", invalid)
		}
	}
}

func TestClaudeREFStrictChildIdentity(t *testing.T) {
	key := InputKey(SourceClaudeCode, "/root")
	identity := `["root<&>","child日本語"]`
	ref := IdentityREF(key, SourceClaudeCode, identity)
	gotKey, source, got, err := parseREF(ref)
	must(t, err)
	if gotKey != key || source != SourceClaudeCode || got != identity {
		t.Fatalf("parse=%s %s %s", gotKey, source, got)
	}
	for _, invalid := range []string{`["root",""]`, `["root","child","grandchild"]`, `[ "root", "child" ]`} {
		if _, _, _, err := parseREF(IdentityREF(key, SourceClaudeCode, invalid)); err == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
}

func TestREFIdentityPartCountsBySource(t *testing.T) {
	for _, test := range []struct {
		source       Source
		acceptsChild bool
	}{
		{SourceClaudeCode, true},
		{SourceCodex, false},
		{SourceCursorAgent, false},
	} {
		key := InputKey(test.source, "/root")
		for _, identity := range []struct {
			json  string
			valid bool
		}{
			{`[]`, false},
			{`["root"]`, true},
			{`["root","child"]`, test.acceptsChild},
			{`["root","child","grandchild"]`, false},
		} {
			ref := IdentityREF(key, test.source, identity.json)
			if _, _, _, err := parseREF(ref); (err == nil) != identity.valid {
				t.Errorf("parse %s identity %s: got %v, valid = %t", test.source, identity.json, err, identity.valid)
			}
		}
	}
}
