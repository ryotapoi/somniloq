package main

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/core"
)

func TestEveryFlagIsDocumentedInHelpAndBothREADMEs(t *testing.T) {
	openDB := func() (*core.DB, error) { return nil, errors.New("help must not open the database") }
	help := map[string]func(*bytes.Buffer) (int, error){
		"import": func(errOut *bytes.Buffer) (int, error) {
			return importConfiguredCmd([]string{"--help"}, func(bool) (*core.DB, error) { return openDB() }, config{}, strings.NewReader(""), &bytes.Buffer{}, errOut, false)
		},
		"show": func(errOut *bytes.Buffer) (int, error) {
			return showCmd([]string{"--help"}, openDB, config{}, &bytes.Buffer{}, errOut)
		},
		"search": func(errOut *bytes.Buffer) (int, error) {
			return searchCmd([]string{"--help"}, openDB, config{}, &bytes.Buffer{}, errOut)
		},
		"projects": func(errOut *bytes.Buffer) (int, error) {
			return projectsCmd([]string{"--help"}, openDB, config{}, &bytes.Buffer{}, errOut)
		},
	}
	docs := map[string]string{}
	for _, name := range []string{"README.md", "README.ja.md"} {
		data, err := os.ReadFile("../../" + name)
		if err != nil {
			t.Fatal(err)
		}
		docs[name] = string(data)
	}
	for command, run := range help {
		var errOut bytes.Buffer
		if code, err := run(&errOut); code != 0 || err != nil {
			t.Fatalf("%s --help: code=%d err=%v", command, code, err)
		}
		docs["help"] = errOut.String()
		configCommandFlagSet(command).VisitAll(func(f *flag.Flag) {
			mention := regexp.MustCompile(`(^|[^\w-])--?` + regexp.QuoteMeta(f.Name) + `\b`)
			for where, text := range docs {
				if !mention.MatchString(text) {
					t.Errorf("%s --%s is missing from %s; describe every flag in help, README.md, and README.ja.md", command, f.Name, where)
				}
			}
		})
	}
}
