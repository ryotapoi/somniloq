package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type SessionRow struct {
	InputID        int64
	InputKey       string
	REF            string
	Source         Source
	Identity       string
	RootIdentity   string
	RootREF        string
	ParentIdentity string
	ParentREF      string
}

type SessionFilter struct {
	Since string
	Until string
}

const sessionSelect = `
 SELECT s.input_id, i.input_key, s.source, s.identity, s.root_identity, s.parent_identity
 FROM sessions s
 JOIN inputs i ON s.input_id=i.id`

func scanSession(scan func(dest ...any) error) (SessionRow, error) {
	var r SessionRow
	if err := scan(&r.InputID, &r.InputKey, storedSource{&r.Source}, &r.Identity, &r.RootIdentity, &r.ParentIdentity); err != nil {
		return SessionRow{}, err
	}
	r.REF = IdentityREF(r.InputKey, r.Source, r.Identity)
	return r, nil
}

func (d *Snapshot) sessionsInNamespace(namespace sessionNamespace) ([]SessionRow, error) {
	rows, err := d.tx.Query(sessionSelect+` WHERE s.input_id=? AND s.source=?`, namespace.inputID, namespace.source)
	if err != nil {
		return nil, fmt.Errorf("resolve sessions: %w", err)
	}
	defer rows.Close()

	result := []SessionRow{}
	for rows.Next() {
		r, err := scanSession(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("resolve sessions: scan row: %w", err)
		}
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("resolve sessions: iterate rows: %w", err)
	}
	return result, nil
}

type timestampColumn struct {
	sql string
}

var (
	sessionStartedAtColumn = timestampColumn{sql: "s.started_at"}
	messageTimestampColumn = timestampColumn{sql: "m.timestamp"}
)

func timeFilterConditions(filter SessionFilter, column timestampColumn) (conditions []string, args []any) {
	if filter.Since != "" || filter.Until != "" {
		conditions = append(conditions, column.sql+" <> ''")
	}
	if filter.Since != "" {
		conditions = append(conditions, "rfc3339_instant_key("+column.sql+") >= rfc3339_instant_key(?)")
		args = append(args, filter.Since)
	}
	if filter.Until != "" {
		conditions = append(conditions, "rfc3339_instant_key("+column.sql+") < rfc3339_instant_key(?)")
		args = append(args, filter.Until)
	}
	return conditions, args
}

type ProjectRow struct {
	RepoPath     string
	SessionCount int
}

func (d *Snapshot) ListProjects(filter SessionFilter) ([]ProjectRow, error) {
	query := `SELECT COALESCE(MIN(s.repo_path), ''), COUNT(*)
	FROM sessions s`

	conditions, args := timeFilterConditions(filter, sessionStartedAtColumn)
	if len(conditions) > 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}

	query += " GROUP BY COALESCE(s.repo_path, '') ORDER BY MAX(rfc3339_utc_nanos(s.started_at)) DESC"

	rows, err := d.tx.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("list projects: query: %w", err)
	}
	defer rows.Close()

	result := []ProjectRow{}
	for rows.Next() {
		var r ProjectRow
		if err := rows.Scan(&r.RepoPath, &r.SessionCount); err != nil {
			return nil, fmt.Errorf("list projects: scan row: %w", err)
		}
		result = append(result, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list projects: iterate rows: %w", err)
	}
	return result, nil
}

func (d *Snapshot) lookupSession(ref string) (*SessionRow, error) {
	key, source, id, err := parseREF(ref)
	if err != nil {
		return nil, err
	}
	r, err := scanSession(d.tx.QueryRow(sessionSelect+` WHERE i.input_key=? AND s.source=? AND s.identity=?`, key, source, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &r, nil
}
