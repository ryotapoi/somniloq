package ingest

import "strings"

type Source string

const (
	SourceClaudeCode  Source = "claude_code"
	SourceCodex       Source = "codex"
	SourceCursorAgent Source = "cursor_agent"
)

type ParentRelation string

const (
	ParentUnsupported   ParentRelation = "unsupported"
	ParentExplicitLinks ParentRelation = "explicit-links"
	ParentIdentityRoot  ParentRelation = "identity-root"
)

type sourceTraits struct {
	source                        Source
	maxIdentityParts              int
	parentRelation                ParentRelation
	allowsCyclicParents           bool
	countsSidechainBody           bool
	hasImportTransactionExtension bool
}

var sources = [...]sourceTraits{
	{
		source:              SourceClaudeCode,
		maxIdentityParts:    2,
		parentRelation:      ParentIdentityRoot,
		countsSidechainBody: true,
	},
	{
		source:              SourceCodex,
		maxIdentityParts:    1,
		parentRelation:      ParentExplicitLinks,
		allowsCyclicParents: true,
		countsSidechainBody: true,
	},
	{
		source:                        SourceCursorAgent,
		maxIdentityParts:              1,
		parentRelation:                ParentUnsupported,
		hasImportTransactionExtension: true,
	},
}

var Sources = func() []Source {
	ordered := make([]Source, 0, len(sources))
	for _, traits := range sources {
		ordered = append(ordered, traits.source)
	}
	return ordered
}()

func (s Source) CLIName() string {
	return strings.ReplaceAll(string(s), "_", "-")
}

func ParseCLIName(name string) (Source, bool) {
	for _, traits := range sources {
		if traits.source.CLIName() == name {
			return traits.source, true
		}
	}
	return "", false
}

func ParseSourceID(id string) (Source, bool) {
	for _, traits := range sources {
		if string(traits.source) == id {
			return traits.source, true
		}
	}
	return "", false
}

func (s Source) traits() sourceTraits {
	for _, traits := range sources {
		if s == traits.source {
			return traits
		}
	}
	return sourceTraits{}
}

func (s Source) AcceptsIdentityParts(count int) bool {
	return count > 0 && count <= s.traits().maxIdentityParts
}

func (s Source) ParentRelation() ParentRelation {
	return s.traits().parentRelation
}

func (s Source) AllowsCyclicParents() bool {
	return s.traits().allowsCyclicParents
}

func (s Source) CountsSidechainBody() bool {
	return s.traits().countsSidechainBody
}

func (s Source) HasImportTransactionExtension() bool {
	return s.traits().hasImportTransactionExtension
}
