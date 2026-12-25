package ingest

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
)

const readBufferSize = 64 * 1024

const MaxUnparsedDiagnostics = 5

type LineOutcome int

const (
	LineIgnored LineOutcome = iota
	LineWroteBody
	LineUnparsed
)

type LineResult struct {
	Outcome    LineOutcome
	Diagnostic error
}

type ProcessResult struct {
	UnparsedLines       int
	UnparsedDiagnostics []error
}

type FileHandler interface {
	Begin(path string, offset int64) error
	HandleLine(tx ImportTransaction, line []byte) (LineResult, error)
}

func ProcessJSONL(newTransaction NewImportTransaction, source Source, handler FileHandler, path string, offset int64) (ProcessResult, error) {
	var result ProcessResult

	if err := handler.Begin(path, offset); err != nil {
		return result, err
	}

	f, err := os.Open(path)
	if err != nil {
		return result, err
	}
	defer f.Close()

	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return result, err
		}
	}

	tx, err := newTransaction()
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	hasBody := offset > 0
	var unparsedTailBytes int64
	consumed, err := ForEachLine(f, func(line []byte) error {
		lineResult, herr := handler.HandleLine(tx, line)
		if herr != nil {
			return herr
		}
		switch lineResult.Outcome {
		case LineWroteBody:
			hasBody = true
		case LineUnparsed:
			if line[len(line)-1] != '\n' {
				unparsedTailBytes = int64(len(line))
			}
			result.UnparsedLines++
			if lineResult.Diagnostic != nil && len(result.UnparsedDiagnostics) < MaxUnparsedDiagnostics {
				result.UnparsedDiagnostics = append(result.UnparsedDiagnostics, lineResult.Diagnostic)
			}
		}
		return nil
	})
	if err != nil {
		return result, err
	}

	if !hasBody {
		return result, nil
	}

	readEnd := offset + consumed
	if err := tx.UpsertImportState(ImportState{
		JSONLPath:  path,
		Source:     source,
		FileSize:   readEnd,
		LastOffset: readEnd - unparsedTailBytes,
	}); err != nil {
		return result, fmt.Errorf("upsert import state: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return result, err
	}
	return result, nil
}

var ErrDrainRemainingLines = errors.New("drain remaining lines")

func ForEachLine(r io.Reader, fn func(line []byte) error) (int64, error) {
	reader := bufio.NewReaderSize(r, readBufferSize)
	var consumed int64
	for {
		line, err := reader.ReadBytes('\n')
		if len(line) > 0 {
			consumed += int64(len(line))
			switch ferr := fn(line); ferr {
			case nil:
			case ErrDrainRemainingLines:
				if err == nil {
					drained, err := io.Copy(io.Discard, struct{ io.Reader }{reader})
					return consumed + drained, err
				}
			default:
				return consumed, ferr
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return consumed, nil
			}
			return consumed, err
		}
	}
}
