package core

import (
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"modernc.org/sqlite"
)

var ownerBodyCondition = func() string {
	var sources []string
	for _, source := range Sources {
		if source.CountsSidechainBody() {
			sources = append(sources, "'"+strings.ReplaceAll(string(source), "'", "''")+"'")
		}
	}
	return `m.membership = 'body' AND (m.source IN (` + strings.Join(sources, ", ") + `) OR COALESCE(m.is_sidechain, 0) = 0)`
}()

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("rfc3339_instant_key", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		raw, ok := args[0].(string)
		if !ok || raw == "" {
			return nil, nil
		}
		instant, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil {
			return nil, nil
		}
		return instantKey(instant), nil
	})
}

// UTC timestamp text ceases to sort by instant outside four-digit years.
// SQLite compares BLOBs bytewise, so place signed seconds in unsigned order first.
func instantKey(instant time.Time) []byte {
	var key [12]byte
	binary.BigEndian.PutUint64(key[:8], uint64(instant.Unix())^(1<<63))
	binary.BigEndian.PutUint32(key[8:], uint32(instant.Nanosecond()))
	return key[:]
}

// MessageRow carries the original block and physical provenance of a body row.
type MessageRow struct {
	UUID       string
	Role       string
	Content    string
	Timestamp  string
	Blocks     []string
	Number     int
	OriginPath string
	OriginLine int
	PayloadID  string
}

func (d *DB) getIdentityMessages(inputID int64, source Source, identity string) ([]MessageRow, error) {
	return getSessionMessagesFiltered(d.db, SessionRow{InputID: inputID, Source: source, Identity: identity}, MessageFilter{}, nil, 0)
}

type MessageFilter struct {
	Role                 string
	MinNumber, MaxNumber int
	Since, Until         *time.Time
}

var sessionMessagesSQL = ` FROM messages m WHERE input_id=? AND source=? AND identity=? AND ` + ownerBodyCondition

const messageOrderSQL = ` ORDER BY CASE WHEN number > 0 THEN 0 ELSE 1 END, number, rowid`

func messageFilterSQL(filter MessageFilter) (string, []any) {
	var clauses []string
	var args []any
	if filter.Role != "" {
		clauses = append(clauses, "role = ?")
		args = append(args, filter.Role)
	}
	if filter.MinNumber > 0 {
		clauses = append(clauses, "number >= ?")
		args = append(args, filter.MinNumber)
	}
	if filter.MaxNumber > 0 {
		clauses = append(clauses, "number <= ?")
		args = append(args, filter.MaxNumber)
	}
	if filter.Since != nil {
		clauses = append(clauses, "rfc3339_instant_key(m.timestamp) >= ?")
		args = append(args, instantKey(*filter.Since))
	}
	if filter.Until != nil {
		clauses = append(clauses, "rfc3339_instant_key(m.timestamp) < ?")
		args = append(args, instantKey(*filter.Until))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " AND " + strings.Join(clauses, " AND "), args
}

func (d *Snapshot) CountSessionMessages(session SessionRow, filter MessageFilter) (int, error) {
	condition, filterArgs := messageFilterSQL(filter)
	query := `SELECT count(*)` + sessionMessagesSQL + condition
	args := append([]any{session.InputID, session.Source, session.Identity}, filterArgs...)
	var count int
	if err := d.tx.QueryRow(query, args...).Scan(&count); err != nil {
		return 0, fmt.Errorf("count messages: %w", err)
	}
	return count, nil
}

func (d *Snapshot) GetSessionMessagesFiltered(session SessionRow, filter MessageFilter, limit *int, offset int) ([]MessageRow, error) {
	return getSessionMessagesFiltered(d.tx, session, filter, limit, offset)
}

func getSessionMessagesFiltered(e execer, session SessionRow, filter MessageFilter, limit *int, offset int) ([]MessageRow, error) {
	condition, filterArgs := messageFilterSQL(filter)
	const payloadSQL = `SELECT uuid, role, content, timestamp, blocks_json, number, origin_path, origin_line, payload_id`
	fromSQL := sessionMessagesSQL + condition
	var pageSQL string
	args := append([]any{session.InputID, session.Source, session.Identity}, filterArgs...)
	if limit != nil {
		pageSQL = ` LIMIT ? OFFSET ?`
		args = append(args, *limit, offset)
	} else if offset > 0 {
		pageSQL = ` LIMIT -1 OFFSET ?`
		args = append(args, offset)
	}
	query := payloadSQL + fromSQL + messageOrderSQL + pageSQL
	if pageSQL != "" && (filter.Since != nil || filter.Until != nil) {
		// If payloads are in the sort projection, SQLite may copy them before OFFSET.
		query = payloadSQL + ` FROM messages WHERE rowid IN (SELECT rowid` +
			fromSQL + messageOrderSQL + pageSQL + `)` + messageOrderSQL
	}
	rows, err := e.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("get messages: query: %w", err)
	}
	return scanMessages(rows, "get messages")
}

func scanMessages(rows *sql.Rows, operation string) ([]MessageRow, error) {
	defer rows.Close()

	result := []MessageRow{}
	for rows.Next() {
		var m MessageRow
		var blocksJSON string
		if err := rows.Scan(&m.UUID, &m.Role, &m.Content, &m.Timestamp, &blocksJSON, &m.Number, &m.OriginPath, &m.OriginLine, &m.PayloadID); err != nil {
			return nil, fmt.Errorf("%s: scan row: %w", operation, err)
		}
		if err := json.Unmarshal([]byte(blocksJSON), &m.Blocks); err != nil {
			return nil, fmt.Errorf("%s: decode blocks: %w", operation, err)
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("%s: iterate rows: %w", operation, err)
	}
	return result, nil
}
