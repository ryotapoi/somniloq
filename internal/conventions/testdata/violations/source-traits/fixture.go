package fixture

import (
	"github.com/ryotapoi/somniloq/internal/core"
	adapter "github.com/ryotapoi/somniloq/internal/ingest"
)

func violations(source core.Source, id string) {
	_ = source == core.SourceCodex
	_ = "cursor_agent" != source
	switch source {
	case adapter.SourceClaudeCode:
	}
	switch core.SourceCodex {
	case source:
	case "codex":
	}
	_ = (core.Source)(id)
	_ = adapter.Source(id)
	_ = core.ImportSource(id)
}

func allowed(left core.Source, right adapter.Source, bySource map[core.Source]bool, unrelated string) {
	_ = left == right
	_ = unrelated == "claude_code"
	_ = bySource[core.SourceClaudeCode]
	_ = string(left)
	switch left {
	case right:
	}
}
