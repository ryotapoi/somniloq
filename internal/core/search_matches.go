package core

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// PatternMatcher preserves the caller's pattern order for occurrence indexes.
type PatternMatcher struct{ patterns []*regexp.Regexp }

func CompilePatterns(patterns []string, fixed bool) (*PatternMatcher, error) {
	if len(patterns) == 0 {
		return nil, fmt.Errorf("at least one pattern is required")
	}
	m := &PatternMatcher{}
	for i, p := range patterns {
		if p == "" {
			return nil, fmt.Errorf("empty pattern %d", i+1)
		}
		if fixed {
			p = regexp.QuoteMeta(p)
		}
		r, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern %d: %q", i+1, err)
		}
		m.patterns = append(m.patterns, r)
	}
	return m, nil
}

type MatchSpan struct {
	StartByte, EndByte  int
	PatternIndexes      []int
	MatchText, LineText string
}

func (m *PatternMatcher) FindAll(text string) []MatchSpan {
	bySpan := map[[2]int][]int{}
	for i, p := range m.patterns {
		for _, s := range p.FindAllStringIndex(text, -1) {
			k := [2]int{s[0], s[1]}
			bySpan[k] = append(bySpan[k], i+1)
		}
	}
	spans := make([]MatchSpan, 0, len(bySpan))
	for k, indexes := range bySpan {
		spans = append(spans, MatchSpan{k[0], k[1], indexes, text[k[0]:k[1]], ""})
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].StartByte != spans[j].StartByte {
			return spans[i].StartByte < spans[j].StartByte
		}
		return spans[i].EndByte < spans[j].EndByte
	})
	if len(spans) == 0 {
		return spans
	}
	var newlines []int
	for start := 0; start < len(text); {
		next := strings.IndexByte(text[start:], '\n')
		if next < 0 {
			break
		}
		start += next + 1
		newlines = append(newlines, start-1)
	}
	for i := range spans {
		spans[i].LineText = matchLines(text, newlines, spans[i].StartByte, spans[i].EndByte)
	}
	return spans
}

// LF belongs to the preceding line; an exclusive end after LF does not include
// the following line. A zero-width match after LF belongs to the following line.
func matchLines(text string, newlines []int, start, end int) string {
	first := 0
	if before := sort.SearchInts(newlines, start) - 1; before >= 0 {
		first = newlines[before] + 1
	}
	last := start
	if end > start {
		last = end - 1
	}
	stop := len(text)
	if after := sort.SearchInts(newlines, last); after < len(newlines) {
		stop = newlines[after]
	}
	return text[first:stop]
}

type SearchOccurrence struct {
	REF              string  `json:"ref"`
	MessageNumber    int     `json:"messageNumber"`
	OccurrenceNumber int     `json:"occurrenceNumber"`
	Role             string  `json:"role"`
	Timestamp        *string `json:"timestamp"`
	StartByte        int     `json:"startByte"`
	EndByte          int     `json:"endByte"`
	PatternIndexes   []int   `json:"patternIndexes"`
	MatchText        string  `json:"matchText"`
	LineText         string  `json:"lineText"`
}

type searchBody struct {
	ref, role, content, timestamp string
	number                        int
}

// OccurrenceSearch contains the saved bodies selected for a detailed search.
type OccurrenceSearch struct {
	bodies []searchBody
}

// ReadOccurrenceSearch reads one selected conversation and confirmed descendants.
// Resolve scope inside the same ReadSnapshot callback so relations, filters and
// bodies use one saved database state.
func (d *DB) ReadOccurrenceSearch(scope *SessionResolution, filter SessionFilter, candidates SearchCandidates) (OccurrenceSearch, error) {
	owners, err := d.searchOwners()
	if err != nil {
		return OccurrenceSearch{}, err
	}
	descendants := map[string]bool{}
	for _, s := range scope.Descendants {
		descendants[s.REF] = true
	}
	selected := []searchCandidate{}
	for _, s := range owners {
		if descendants[s.REF] && candidates.accepts(s) {
			selected = append(selected, s.candidate(""))
		}
	}
	rows, err := d.queryCandidateBodies(selected, filter,
		"c.input_key,m.source,m.identity,m.role,m.content,m.timestamp,m.number",
		"c.input_key,m.source,m.identity,m.number")
	if err != nil {
		return OccurrenceSearch{}, err
	}
	defer rows.Close()
	// Keep the bodies so occurrence matching cannot hold the read snapshot open and block an import.
	var bodies []searchBody
	for rows.Next() {
		var body searchBody
		var key, id string
		var source Source
		if err := rows.Scan(&key, &source, &id, &body.role, &body.content, &body.timestamp, &body.number); err != nil {
			return OccurrenceSearch{}, err
		}
		body.ref = IdentityREF(key, source, id)
		bodies = append(bodies, body)
	}
	if err := rows.Err(); err != nil {
		return OccurrenceSearch{}, err
	}
	return OccurrenceSearch{bodies: bodies}, nil
}

// Match uses the saved bodies after the read snapshot has ended.
func (search OccurrenceSearch) Match(matcher *PatternMatcher, all bool) []SearchOccurrence {
	byREF := map[string][]searchBody{}
	for _, b := range search.bodies {
		byREF[b.ref] = append(byREF[b.ref], b)
	}
	result := []SearchOccurrence{}
	seen := make([]bool, len(matcher.patterns))
	for _, ref := range slices.Sorted(maps.Keys(byREF)) {
		for _, msg := range byREF[ref] {
			var timestamp *string
			if msg.timestamp != "" {
				v := msg.timestamp
				timestamp = &v
			}
			for i, span := range matcher.FindAll(msg.content) {
				for _, index := range span.PatternIndexes {
					seen[index-1] = true
				}
				result = append(result, SearchOccurrence{ref, msg.number, i + 1, msg.role, timestamp, span.StartByte, span.EndByte, span.PatternIndexes, span.MatchText, span.LineText})
			}
		}
	}
	if all {
		for _, hit := range seen {
			if !hit {
				return []SearchOccurrence{}
			}
		}
	}
	return result
}
