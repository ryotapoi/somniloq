package core

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

type SearchTimeMode string

const (
	SearchTimeActive  SearchTimeMode = "active"
	SearchTimeStarted SearchTimeMode = "started"
	SearchTimeLast    SearchTimeMode = "last"
	SearchTimeOverlap SearchTimeMode = "overlap"
)

func ParseSearchTimeMode(name string) (SearchTimeMode, bool) {
	mode := SearchTimeMode(name)
	return mode, mode.valid()
}

func (mode SearchTimeMode) valid() bool {
	switch mode {
	case SearchTimeActive, SearchTimeStarted, SearchTimeLast, SearchTimeOverlap:
		return true
	}
	return false
}

// SearchCandidates selects saved owners before their bodies are read or matched.
type SearchCandidates struct {
	Inputs        []string
	Sources       []Source
	Projects      []string
	ProjectPaths  []string // Literal saved repo_path alternatives to basename substrings.
	ImportedSince string
}

type SearchGroup struct {
	REF            string   `json:"ref"`
	Input          *string  `json:"input"`
	Source         Source   `json:"source"`
	Project        *string  `json:"project"`
	Title          *string  `json:"title"`
	StartedAt      *string  `json:"startedAt"`
	LastAt         *string  `json:"lastAt"`
	ImportedAt     *string  `json:"importedAt"`
	Members        []string `json:"members"`
	MatchedMembers []string `json:"matchedMembers"`
	MemberCount    int      `json:"memberCount"`
}

type searchOwner struct {
	SessionRow
	input, project, title, imported *string
	first, last                     *string
}

func (c SearchCandidates) accepts(s searchOwner) bool {
	if c.ImportedSince != "" {
		if s.imported == nil {
			return false
		}
		imported, err := time.Parse(time.RFC3339Nano, *s.imported)
		lower, lowerErr := time.Parse(time.RFC3339Nano, c.ImportedSince)
		if err != nil || lowerErr != nil || imported.Before(lower) {
			return false
		}
	}
	if len(c.Inputs) > 0 {
		found := false
		for _, p := range c.Inputs {
			if s.input != nil && *s.input == p {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if len(c.Sources) > 0 {
		found := false
		for _, source := range c.Sources {
			if s.Source == source {
				found = true
			}
		}
		if !found {
			return false
		}
	}
	if len(c.Projects) > 0 || len(c.ProjectPaths) > 0 {
		found := false
		if s.project != nil && *s.project != "" {
			for _, p := range c.ProjectPaths {
				if *s.project == p {
					found = true
				}
			}
			name := filepath.Base(*s.project)
			for _, p := range c.Projects {
				if strings.Contains(name, p) {
					found = true
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (d *DB) searchOwners() ([]searchOwner, error) {
	rows, err := d.execer().Query(`SELECT s.input_id,i.input_key,s.source,s.identity,s.session_id,s.parent_identity,s.root_identity,i.root,s.repo_path,s.custom_title,s.imported_at FROM sessions s JOIN inputs i ON i.id=s.input_id
`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := []searchOwner{}
	for rows.Next() {
		var s searchOwner
		var key string
		if err := rows.Scan(&s.InputID, &key, &s.Source, &s.Identity, &s.SessionID, &s.ParentIdentity, &s.RootIdentity, &s.input, &s.project, &s.title, &s.imported); err != nil {
			return nil, err
		}
		s.REF = IdentityREF(key, s.Source, s.Identity)
		if s.input != nil && *s.input == savedHistoryRoot {
			s.input = nil
		}
		if s.project != nil {
			s.RepoPath = *s.project
		}
		owners = append(owners, s)
	}
	return owners, rows.Err()
}

// updateKnownTime compares instants while retaining the original timestamp.
func updateKnownTime(current **string, raw string, latest bool) {
	parsed, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil {
		return
	}
	if *current != nil {
		old, _ := time.Parse(time.RFC3339Nano, **current)
		if latest && !parsed.After(old) || !latest && !parsed.Before(old) {
			return
		}
	}
	value := raw
	*current = &value
}

func (d *DB) readOwnerTimes(owners []*searchOwner) error {
	type ownerKey struct {
		InputID  int64  `json:"inputID"`
		Source   Source `json:"source"`
		Identity string `json:"identity"`
	}
	keys := make([]ownerKey, 0, len(owners))
	for _, s := range owners {
		keys = append(keys, ownerKey{s.InputID, s.Source, s.Identity})
	}
	encoded, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	rows, err := d.execer().Query(`SELECT member.key,m.timestamp
		FROM json_each(?) member CROSS JOIN messages m
		  ON m.input_id=json_extract(member.value,'$.inputID')
		  AND m.source=json_extract(member.value,'$.source')
		  AND m.identity=json_extract(member.value,'$.identity')
		WHERE `+ownerBodyCondition, string(encoded))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var i int
		var raw string
		if err := rows.Scan(&i, &raw); err != nil {
			return err
		}
		updateKnownTime(&owners[i].first, raw, false)
		updateKnownTime(&owners[i].last, raw, true)
	}
	return rows.Err()
}

const searchCandidateOwnersCTE = `WITH candidates AS (
 SELECT candidate.key AS owner_index,i.id AS input_id,i.input_key,json_extract(candidate.value,'$.source') AS source,json_extract(candidate.value,'$.identity') AS identity
 FROM json_each(?) candidate JOIN inputs i ON i.id=json_extract(candidate.value,'$.inputID')
)`

const searchCandidateMessageKey = `m.input_id=c.input_id AND m.source=c.source AND m.identity=c.identity`

type searchCandidate struct {
	InputID  int64  `json:"inputID"`
	Source   Source `json:"source"`
	Identity string `json:"identity"`
	groupKey string
}

func (s searchOwner) candidate(groupKey string) searchCandidate {
	return searchCandidate{
		InputID:  s.InputID,
		Source:   s.Source,
		Identity: s.Identity,
		groupKey: groupKey,
	}
}

func (d *DB) activeCandidateRefs(candidates []searchCandidate, filter SessionFilter) (map[string]bool, error) {
	encoded, err := json.Marshal(candidates)
	if err != nil {
		return nil, err
	}
	conditions, args := timeFilterConditions(filter, messageTimestampColumn)
	conditions = append([]string{searchCandidateMessageKey, ownerBodyCondition}, conditions...)
	q := searchCandidateOwnersCTE + `
 SELECT c.input_key,c.source,c.identity FROM candidates c
 WHERE EXISTS (SELECT 1 FROM messages m WHERE ` + strings.Join(conditions, " AND ") + `)`
	rows, err := d.execer().Query(q, append([]any{string(encoded)}, args...)...)
	if err != nil {
		return nil, fmt.Errorf("active candidates: %w", err)
	}
	defer rows.Close()
	active := map[string]bool{}
	for rows.Next() {
		var key, id string
		var source Source
		if err := rows.Scan(&key, &source, &id); err != nil {
			return nil, err
		}
		active[IdentityREF(key, source, id)] = true
	}
	return active, rows.Err()
}

func (d *DB) queryCandidateBodies(candidates []searchCandidate, filter SessionFilter, columns, orderBy string) (*sql.Rows, error) {
	encoded, err := json.Marshal(candidates)
	if err != nil {
		return nil, err
	}
	q := searchCandidateOwnersCTE + `
 SELECT ` + columns + `
 FROM candidates c JOIN messages m ON ` + searchCandidateMessageKey + `
 WHERE ` + ownerBodyCondition
	conditions, args := timeFilterConditions(filter, messageTimestampColumn)
	if len(conditions) > 0 {
		q += " AND " + strings.Join(conditions, " AND ")
	}
	args = append([]any{string(encoded)}, args...)
	if orderBy != "" {
		q += " ORDER BY " + orderBy
	}
	rows, err := d.execer().Query(q, args...)
	if err != nil {
		return nil, fmt.Errorf("candidate bodies: %w", err)
	}
	return rows, nil
}

// SearchGroups returns the complete filtered group set. The caller pages only
// after this read, within the same ReadSnapshot used for all related data.
func (d *DB) SearchGroups(candidates SearchCandidates, filter SessionFilter, matcher *PatternMatcher, all bool, mode SearchTimeMode) ([]SearchGroup, error) {
	if !mode.valid() {
		return nil, fmt.Errorf("invalid search time mode %q", mode)
	}
	owners, err := d.searchOwners()
	if err != nil {
		return nil, err
	}
	sessions := []SessionRow{}
	byREF := map[string]*searchOwner{}
	allowed := map[string]bool{}
	for i := range owners {
		s := &owners[i]
		sessions = append(sessions, s.SessionRow)
		byREF[s.REF] = s
		if candidates.accepts(*s) {
			allowed[s.REF] = true
		}
	}
	if len(allowed) == 0 {
		return []SearchGroup{}, nil
	}
	selectedGroups := slices.DeleteFunc(resolveSessionGroups(sessions), func(group *SessionResolution) bool {
		return !slices.ContainsFunc(group.Members, func(member SessionRow) bool { return allowed[member.REF] })
	})
	var groupOwners []*searchOwner
	for _, group := range selectedGroups {
		for _, member := range group.Members {
			groupOwners = append(groupOwners, byREF[member.REF])
		}
	}
	if err = d.readOwnerTimes(groupOwners); err != nil {
		return nil, err
	}
	type orderedGroup struct {
		item SearchGroup
		key  string
	}
	groups := []orderedGroup{}
	for _, g := range selectedGroups {
		item := SearchGroup{REF: g.RepresentativeREF, Source: g.Self.Source, Members: []string{}, MatchedMembers: []string{}}
		if g.Root != nil {
			root := byREF[g.Root.REF]
			item.Input = root.input
			item.Project = root.project
			item.Title = root.title
		} else {
			item.Input = byREF[g.Self.REF].input
		}
		for _, member := range g.Members {
			s := byREF[member.REF]
			item.Members = append(item.Members, s.REF)
			if s.first != nil {
				updateKnownTime(&item.StartedAt, *s.first, false)
			}
			if s.last != nil {
				updateKnownTime(&item.LastAt, *s.last, true)
			}
			if s.imported != nil {
				updateKnownTime(&item.ImportedAt, *s.imported, true)
			}
			if allowed[s.REF] {
				item.MatchedMembers = append(item.MatchedMembers, s.REF)
			}
		}
		if !searchGroupInPeriod(item, filter, mode) {
			continue
		}
		item.MemberCount = len(item.Members)
		groups = append(groups, orderedGroup{item, g.GroupKey})
	}
	if len(groups) > 0 && (matcher != nil || mode == SearchTimeActive && (filter.Since != "" || filter.Until != "")) {
		var selected []searchCandidate
		for _, group := range groups {
			for _, ref := range group.item.MatchedMembers {
				selected = append(selected, byREF[ref].candidate(group.key))
			}
		}
		if matcher == nil {
			active, err := d.activeCandidateRefs(selected, filter)
			if err != nil {
				return nil, err
			}
			groups = slices.DeleteFunc(groups, func(group orderedGroup) bool {
				return !slices.ContainsFunc(group.item.MatchedMembers, func(ref string) bool { return active[ref] })
			})
		} else {
			bodyFilter := filter
			if mode != SearchTimeActive {
				bodyFilter = SessionFilter{}
			}
			matches, err := d.matchCandidateBodies(selected, bodyFilter, matcher, all)
			if err != nil {
				return nil, err
			}
			groups = slices.DeleteFunc(groups, func(group orderedGroup) bool {
				return !matches[group.key]
			})
		}
	}
	sort.Slice(groups, func(i, j int) bool {
		a, b := groups[i].item.LastAt, groups[j].item.LastAt
		if a == nil && b != nil {
			return false
		}
		if a != nil && b == nil {
			return true
		}
		if a != nil && b != nil {
			left, _ := time.Parse(time.RFC3339Nano, *a)
			right, _ := time.Parse(time.RFC3339Nano, *b)
			if !left.Equal(right) {
				return left.After(right)
			}
		}
		return groups[i].key < groups[j].key
	})
	result := []SearchGroup{}
	for _, g := range groups {
		result = append(result, g.item)
	}
	return result, nil
}

func (d *DB) matchCandidateBodies(candidates []searchCandidate, filter SessionFilter, matcher *PatternMatcher, all bool) (map[string]bool, error) {
	rows, err := d.queryCandidateBodies(candidates, filter, "c.owner_index,m.content", "")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	matches := make(map[string]bool)
	if all && len(matcher.patterns) == 0 {
		for _, candidate := range candidates {
			matches[candidate.groupKey] = true
		}
	}
	pending := make(map[string][]*regexp.Regexp)
	matchAny := !all || len(matcher.patterns) < 2
	for rows.Next() {
		var ownerIndex int
		var content string
		if err := rows.Scan(&ownerIndex, &content); err != nil {
			return nil, err
		}
		groupKey := candidates[ownerIndex].groupKey
		if matches[groupKey] {
			continue
		}
		matchesBody := func(pattern *regexp.Regexp) bool {
			return pattern.MatchString(content)
		}
		if matchAny {
			if slices.ContainsFunc(matcher.patterns, matchesBody) {
				matches[groupKey] = true
			}
			continue
		}
		remaining, started := pending[groupKey]
		if !started {
			remaining = slices.Clone(matcher.patterns)
		}
		remaining = slices.DeleteFunc(remaining, matchesBody)
		if len(remaining) == 0 {
			matches[groupKey] = true
			delete(pending, groupKey)
		} else {
			pending[groupKey] = remaining
		}
	}
	return matches, rows.Err()
}

func searchGroupInPeriod(item SearchGroup, filter SessionFilter, mode SearchTimeMode) bool {
	if mode == SearchTimeActive || filter.Since == "" && filter.Until == "" {
		return true
	}
	if item.StartedAt == nil || item.LastAt == nil {
		return false
	}
	start, _ := time.Parse(time.RFC3339Nano, *item.StartedAt)
	last, _ := time.Parse(time.RFC3339Nano, *item.LastAt)
	lowerTime, upperTime := start, start
	switch mode {
	case SearchTimeStarted:
	case SearchTimeLast:
		lowerTime, upperTime = last, last
	case SearchTimeOverlap:
		lowerTime, upperTime = last, start
	}
	if filter.Since != "" {
		lower, _ := time.Parse(time.RFC3339Nano, filter.Since)
		if lowerTime.Before(lower) {
			return false
		}
	}
	if filter.Until != "" {
		upper, _ := time.Parse(time.RFC3339Nano, filter.Until)
		if !upperTime.Before(upper) {
			return false
		}
	}
	return true
}
