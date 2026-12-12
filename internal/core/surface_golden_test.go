package core

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/ingest"
	"github.com/ryotapoi/somniloq/internal/testutil"
)

var updateGolden = testutil.RegisterGoldenUpdateFlag()

func TestDBSchemaGolden(t *testing.T) {
	db := testDB(t)
	var revision int
	must(t, db.db.QueryRow("PRAGMA user_version").Scan(&revision))
	rows, err := db.db.Query("SELECT type, name, sql FROM sqlite_master ORDER BY type, name")
	must(t, err)
	defer rows.Close()

	var got strings.Builder
	fmt.Fprintf(&got, "PRAGMA user_version = %d\n", revision)
	for rows.Next() {
		var kind, name string
		var statement sql.NullString
		must(t, rows.Scan(&kind, &name, &statement))
		fmt.Fprintf(&got, "\n%s %s\n", kind, name)
		if statement.Valid {
			fmt.Fprintln(&got, statement.String)
		} else {
			fmt.Fprintln(&got, "NULL")
		}
	}
	must(t, rows.Err())
	testutil.CheckGolden(t, "testdata/db-schema.golden", []byte(got.String()), *updateGolden)
}

func TestREFFormatGolden(t *testing.T) {
	key := strings.Repeat("0123456789abcdef", 4)
	identity := ingest.Identity("session", "child/🐈.jsonl")
	var lines []string
	for _, source := range ingest.Sources {
		lines = append(lines, fmt.Sprintf("%s %s", source, IdentityREF(key, source, identity)))
	}
	slices.Sort(lines)
	testutil.CheckGolden(t, "testdata/ref-format.golden", []byte(strings.Join(lines, "\n")+"\n"), *updateGolden)
}
