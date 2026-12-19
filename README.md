# somniloq

[![CI](https://github.com/ryotapoi/somniloq/actions/workflows/ci.yml/badge.svg)](https://github.com/ryotapoi/somniloq/actions/workflows/ci.yml)

somniloq is a local CLI that imports Claude Code, Codex, and Cursor Agent JSONL session logs into SQLite so you can search past conversations across sessions and read their original messages. Use it to get back from a daily note to the work you did and what was actually said on a given day.

English · [日本語](README.ja.md)

## Features

- **Differential import** — Imports only new content from Claude Code, Codex, and Cursor Agent logs in the configured roots
- **Cross-session search** — Find conversations by words in messages, time range, and project
- **Original messages** — Read the original messages of selected conversations as TSV or JSON
- **Built for coding agents** — Call it from a skill to use past sessions as context ([example skill](examples/skills/somniloq/SKILL.md))
- **Fully local** — No external services required. Pure Go + SQLite

## Install

Supports macOS and Linux. Requires Go 1.27.4 or later.

```bash
go install github.com/ryotapoi/somniloq/cmd/somniloq@latest
```

## Quick start

```bash
somniloq config init                      # Create ~/.somniloq/config/default.toml
somniloq import                           # Import new log content
somniloq search --since 2026-10-01        # List conversations active since a date
somniloq search "auth bug"                # Find conversations by words in messages
somniloq show REF --messages 12:18        # Read original messages of a conversation
```

`search` prints a full `slq1:...` REF for each conversation. Copy it as is into `show`.

## Commands

| Command | Use |
|---------|-----|
| `config init` | Create a config. |
| `import` | Import new log content from the configured log roots. |
| `projects` | List projects and session counts. |
| `search` | Find conversations by words, time, input, source, and project. |
| `show` | Read original messages of one or more conversations. |

Run `somniloq <command> --help` for flags and output formats.

## Notes

- `import --full` rebuilds the selected inputs from the current logs. History whose original logs are gone is removed.
- The generated config reads `~/.claude/projects`, `~/.codex/sessions`, and `~/.cursor/projects`. Add `[[inputs]]` entries to read other roots.

## More information

- [CLI output formats](docs/cli-contract.md)
- [Project purpose and non-goals](docs/requirements.md)
- [Changelog](CHANGELOG.md)

## License

[MIT License](LICENSE)

See [THIRD-PARTY-NOTICES.txt](THIRD-PARTY-NOTICES.txt) for license and copyright notices for third-party libraries and Go itself.
