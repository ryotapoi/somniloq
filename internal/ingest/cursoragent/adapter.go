package cursoragent

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

const transcriptDirName = "agent-transcripts"

type Adapter struct{}

func NewAdapter() Adapter { return Adapter{} }

type ImportTransaction interface {
	ingest.ImportTransaction
	LastCursorBodyNumber(sessionID string) (int, error)
}

type NewImportTransaction func() (ImportTransaction, error)

func (Adapter) ScanFiles(rootDir string) ([]string, []error) {
	return ingest.ScanFilesRecursive(rootDir, func(path string, isDir bool) bool {
		rel, err := filepath.Rel(rootDir, path)
		if err != nil {
			return false
		}
		parts := strings.Split(rel, string(filepath.Separator))
		switch len(parts) {
		case 1, 3:
			return isDir
		case 2:
			return isDir && parts[1] == transcriptDirName
		case 4:
			_, ok := transcriptSessionID(path)
			return !isDir && ok
		default:
			return false
		}
	})
}

func (Adapter) ProcessFile(newTransaction NewImportTransaction, path string, offset int64, importedAt string) (ingest.ProcessResult, error) {
	sessionID, err := SessionIDFromPath(path)
	if err != nil {
		return ingest.ProcessResult{}, err
	}
	h := &fileHandler{sessionID: sessionID, importedAt: importedAt}
	return ingest.ProcessJSONL(func() (ingest.ImportTransaction, error) {
		tx, err := newTransaction()
		if err != nil {
			return nil, err
		}
		if offset > 0 {
			lastNumber, err := tx.LastCursorBodyNumber(sessionID)
			if err != nil {
				tx.Rollback()
				return nil, fmt.Errorf("read last saved message number: %w", err)
			}
			h.bodyNumber = max(h.bodyNumber, lastNumber)
		}
		return tx, nil
	}, ingest.SourceCursorAgent, h, path, offset, importedAt)
}

// SessionIDFromPath extracts the session ID from an accepted transcript path.
func SessionIDFromPath(path string) (string, error) {
	sessionID, ok := transcriptSessionID(path)
	if !ok {
		return "", fmt.Errorf("invalid Cursor Agent transcript path: %q", path)
	}
	if !utf8.ValidString(sessionID) {
		return "", fmt.Errorf("invalid UTF-8 in Cursor Agent session ID: %q", path)
	}
	return sessionID, nil
}

func transcriptSessionID(path string) (string, bool) {
	sessionID, ok := strings.CutSuffix(filepath.Base(path), ".jsonl")
	if !ok || sessionID == "" {
		return "", false
	}
	sessionDir := filepath.Dir(path)
	if filepath.Base(sessionDir) != sessionID || filepath.Base(filepath.Dir(sessionDir)) != transcriptDirName {
		return "", false
	}
	return sessionID, true
}

type fileHandler struct {
	path            string
	sessionID       string
	importedAt      string
	lineNumber      int
	bodyNumber      int
	sessionUpserted bool
}

func (h *fileHandler) Begin(path string, offset int64) error {
	h.path = path
	if offset <= 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = ingest.ForEachLine(io.LimitReader(f, offset), -1, func(line []byte) error {
		if len(line) > 0 && line[len(line)-1] == '\n' {
			h.lineNumber++
		}
		_, hasBody, _ := classifyLine(line, h.sessionID, path, h.lineNumber)
		if hasBody {
			h.bodyNumber++
		}
		return nil
	})
	if err != nil {
		return err
	}
	return nil
}

func (h *fileHandler) HandleLine(tx ingest.ImportTransaction, line []byte) (ingest.LineResult, error) {
	h.lineNumber++
	normalized, hasBody, err := classifyLine(line, h.sessionID, h.path, h.lineNumber)
	if err != nil {
		return h.unparsed(err), nil
	}
	if normalized == nil {
		return ingest.LineResult{Outcome: ingest.LineIgnored}, nil
	}
	if !h.sessionUpserted {
		if err := tx.UpsertSession(normalized.Session, h.importedAt); err != nil {
			return ingest.LineResult{}, fmt.Errorf("upsert session: %w", err)
		}
		h.sessionUpserted = true
	}
	if hasBody {
		h.bodyNumber++
		normalized.Message.Number = h.bodyNumber
		if err := tx.InsertMessage(normalized.Message); err != nil {
			return ingest.LineResult{}, fmt.Errorf("insert message: %w", err)
		}
	}
	return ingest.LineResult{Outcome: ingest.LineWroteBody}, nil
}

func (h *fileHandler) unparsed(err error) ingest.LineResult {
	return ingest.LineResult{
		Outcome:    ingest.LineUnparsed,
		Diagnostic: fmt.Errorf("%s:%d: %w", h.path, h.lineNumber, err),
	}
}
