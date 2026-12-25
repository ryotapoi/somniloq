package core

func OpenDB(path string) (*DB, error) { return openDatabase(path, writeDatabase) }

func RootREF(inputKey string, source Source, sessionID string) string {
	return IdentityREF(inputKey, source, rootIdentity(sessionID))
}

type savedSession struct {
	SessionRow
	SessionID       string
	ParentSessionID string
	CWD             string
	RepoPath        string
	StartedAt       string
	EndedAt         string
	CustomTitle     string
}

func (d *DB) UpsertSession(inputID int64, meta SessionMeta, importedAt string) error {
	return upsertSession(d.db, inputID, meta, importedAt)
}

func (d *DB) InsertMessage(inputID int64, msg NormalizedMessage) error {
	return insertMessage(d.db, inputID, msg)
}

func (d *DB) UpsertImportState(inputID int64, state ImportState) error {
	return upsertImportState(d.db, inputID, state)
}

func (d *DB) DeleteInputs(inputIDs []int64) error {
	if len(inputIDs) == 0 {
		return nil
	}
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, inputID := range inputIDs {
		if err := deleteInputData(tx, inputID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (d *DB) ReadSnapshot(read func(*Snapshot) error) error {
	return readSnapshot(d.db, read)
}

func snapshotResult[T any](d *DB, read func(*Snapshot) (T, error)) (T, error) {
	var result T
	err := d.ReadSnapshot(func(snapshot *Snapshot) error {
		var err error
		result, err = read(snapshot)
		return err
	})
	return result, err
}

func (d *DB) GetMessages(inputID int64, source Source, sessionID string) ([]MessageRow, error) {
	return d.getIdentityMessages(inputID, source, rootIdentity(sessionID))
}

func (d *DB) GetIdentityMessages(inputID int64, source Source, identity string) ([]MessageRow, error) {
	return d.getIdentityMessages(inputID, source, identity)
}

func (d *DB) CountSessionMessages(session SessionRow, filter MessageFilter) (int, error) {
	return snapshotResult(d, func(s *Snapshot) (int, error) {
		return s.CountSessionMessages(session, filter)
	})
}

func (d *DB) GetSessionMessagesFiltered(session SessionRow, filter MessageFilter, limit *int, offset int) ([]MessageRow, error) {
	return snapshotResult(d, func(s *Snapshot) ([]MessageRow, error) {
		return s.GetSessionMessagesFiltered(session, filter, limit, offset)
	})
}

func (d *DB) ListSessions() ([]savedSession, error) {
	groups, err := d.SearchGroups(SearchCandidates{}, SessionFilter{}, nil, false, SearchTimeActive)
	if err != nil {
		return nil, err
	}
	var sessions []savedSession
	for _, group := range groups {
		for _, ref := range group.Members {
			session, err := d.LookupSessionREF(ref)
			if err != nil {
				return nil, err
			}
			sessions = append(sessions, *session)
		}
	}
	return sessions, nil
}

func (d *DB) ListProjects(filter SessionFilter) ([]ProjectRow, error) {
	return snapshotResult(d, func(s *Snapshot) ([]ProjectRow, error) {
		return s.ListProjects(filter)
	})
}

func (d *DB) GetSession(inputID int64, source Source, sessionID string) (*savedSession, error) {
	var key string
	if err := d.db.QueryRow(`SELECT input_key FROM inputs WHERE id=?`, inputID).Scan(&key); err != nil {
		return nil, err
	}
	return d.LookupSessionREF(RootREF(key, source, sessionID))
}

func (d *DB) LookupSessionREF(ref string) (*savedSession, error) {
	resolved, err := d.ResolveSession(ref)
	if err != nil || resolved == nil {
		return nil, err
	}
	session := &savedSession{SessionRow: resolved.Self}
	err = d.db.QueryRow(`SELECT session_id, parent_session_id, COALESCE(cwd, ''), COALESCE(repo_path, ''),
		COALESCE(started_at, ''), COALESCE(ended_at, ''), COALESCE(custom_title, '')
		FROM sessions WHERE input_id=? AND identity=?`, session.InputID, session.Identity).Scan(
		&session.SessionID, &session.ParentSessionID, &session.CWD, &session.RepoPath,
		&session.StartedAt, &session.EndedAt, &session.CustomTitle)
	return session, err
}

func (d *DB) ResolveSession(ref string) (*SessionResolution, error) {
	return snapshotResult(d, func(s *Snapshot) (*SessionResolution, error) {
		return s.ResolveSession(ref)
	})
}

func (d *DB) SearchGroups(candidates SearchCandidates, filter SessionFilter, matcher *PatternMatcher, all bool, mode SearchTimeMode) ([]SearchGroup, error) {
	return snapshotResult(d, func(s *Snapshot) ([]SearchGroup, error) {
		return s.SearchGroups(candidates, filter, matcher, all, mode)
	})
}
