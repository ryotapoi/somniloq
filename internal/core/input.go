package core

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

// Input identifies one source's canonical scan root. Name is display-only.
type Input struct {
	Source Source
	Root   string
	Name   string
}

func validSource(source Source) bool {
	return source == SourceClaudeCode || source == SourceCodex || source == SourceCursorAgent
}

func InputKey(source Source, root string) string {
	sum := sha256.Sum256([]byte(string(source) + "\x00" + root))
	return hex.EncodeToString(sum[:])
}

// AbsolutePath expands home and anchors the path without collapsing components.
func AbsolutePath(path, base string) (string, error) {
	if path == "~" || strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = home + path[1:]
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	separator := string(filepath.Separator)
	if base != "" {
		path = strings.TrimRight(base, separator) + separator + path
	}
	if filepath.IsAbs(path) {
		return path, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return strings.TrimRight(cwd, separator) + separator + path, nil
}

// CanonicalPath resolves symlinks and parent references in path order.
// Parent references can cancel components that have not been created.
func CanonicalPath(path, base string) (string, error) {
	path, err := AbsolutePath(path, base)
	if err != nil {
		return "", err
	}
	path = filepath.FromSlash(path)
	separator := string(filepath.Separator)
	volume := filepath.VolumeName(path)
	real := volume + separator
	var missing []string
	for component := range strings.SplitSeq(path[len(volume):], separator) {
		switch component {
		case "", ".":
			continue
		case "..":
			if len(missing) > 0 {
				missing = missing[:len(missing)-1]
				continue
			}
			if _, err := os.Stat(strings.TrimRight(real, separator) + separator + ".."); err != nil {
				return "", err
			}
			real = filepath.Dir(real)
			continue
		}
		if len(missing) > 0 {
			missing = append(missing, component)
			continue
		}
		next := filepath.Join(real, component)
		info, err := os.Lstat(next)
		if os.IsNotExist(err) {
			missing = append(missing, component)
			continue
		}
		if err != nil {
			return "", err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			// EvalSymlinks can skip search checks on parent references in the target.
			if _, err := os.Stat(next); err != nil {
				return "", err
			}
			next, err = filepath.EvalSymlinks(next)
			if err != nil {
				return "", err
			}
		}
		real = next
	}
	return filepath.Join(real, strings.Join(missing, separator)), nil
}

func rootIdentity(sessionID string) string { return ingest.Identity(sessionID) }

func RootREF(inputKey string, source Source, sessionID string) string {
	return IdentityREF(inputKey, source, rootIdentity(sessionID))
}

// IdentityREF identifies a single source conversation in one input.
func IdentityREF(inputKey string, source Source, identity string) string {
	return "slq1:" + inputKey + ":" + string(source) + ":" + base64.RawURLEncoding.EncodeToString([]byte(identity))
}

type REFError struct{}

func (*REFError) Error() string { return "invalid REF: expected slq1 full reference" }

func parseREF(ref string) (key string, source Source, sessionID string, err error) {
	invalid := func() (string, Source, string, error) {
		return "", "", "", &REFError{}
	}
	parts := strings.Split(ref, ":")
	if len(parts) != 4 || parts[0] != "slq1" || len(parts[1]) != 64 {
		return invalid()
	}
	decoded, decodeErr := hex.DecodeString(parts[1])
	if decodeErr != nil || hex.EncodeToString(decoded) != parts[1] {
		return invalid()
	}
	source = Source(parts[2])
	if !validSource(source) {
		return invalid()
	}
	data, decodeErr := base64.RawURLEncoding.DecodeString(parts[3])
	if decodeErr != nil {
		return invalid()
	}
	var identity []string
	if json.Unmarshal(data, &identity) != nil || (len(identity) != 1 && !(source == SourceClaudeCode && len(identity) == 2)) || identity[0] == "" || (len(identity) == 2 && identity[1] == "") {
		return invalid()
	}
	if IdentityREF(parts[1], source, ingest.Identity(identity...)) != ref {
		return invalid()
	}
	return parts[1], source, ingest.Identity(identity...), nil
}

func (d *DB) EnsureInput(input Input) (int64, error) {
	if !validSource(input.Source) || input.Root == "" || input.Root == savedHistoryRoot {
		return 0, fmt.Errorf("invalid input source/root")
	}
	return ensureInput(d.db, input)
}

func ensureInput(e execer, input Input) (int64, error) {
	key := InputKey(input.Source, input.Root)
	_, err := e.Exec(`INSERT INTO inputs(input_key,source,root) VALUES(?,?,?) ON CONFLICT(input_key) DO NOTHING`, key, input.Source, input.Root)
	if err != nil {
		return 0, err
	}
	var id int64
	err = e.QueryRow(`SELECT id FROM inputs WHERE input_key=?`, key).Scan(&id)
	return id, err
}
