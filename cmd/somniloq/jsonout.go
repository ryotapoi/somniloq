package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/ryotapoi/somniloq/internal/core"
)

// validateFormat rejects unsupported --format values. Called before opening
// the DB so a bad value fails fast.
func validateFormat(format string, supported ...string) error {
	if slices.Contains(supported, format) {
		return nil
	}
	return fmt.Errorf("unknown format: %q (supported: %s)", format, strings.Join(supported, ", "))
}

// JSON and TSV expose the same original-message references (ADR 0022).
// JSON keeps stored raw timestamps and strings without TSV sanitizing.
// Show/search emit envelopes; projects emits an array.

type projectJSON struct {
	Project      string `json:"project"`
	SessionCount int    `json:"sessionCount"`
}

type showMessageJSON struct {
	REF           string   `json:"ref"`
	MessageNumber int      `json:"messageNumber"`
	Role          string   `json:"role"`
	Timestamp     *string  `json:"timestamp"`
	Text          string   `json:"text"`
	Blocks        []string `json:"blocks"`
	ParentREF     *string  `json:"parentRef"`
	RootREF       *string  `json:"rootRef"`
}
type page[T any] struct {
	Items []T `json:"items"`
	pageMetadata
}
type showJSON = page[showMessageJSON]

type pageMetadata struct {
	Total      int  `json:"total"`
	Count      int  `json:"count"`
	Limit      *int `json:"limit"`
	Offset     int  `json:"offset"`
	HasMore    bool `json:"hasMore"`
	NextOffset *int `json:"nextOffset"`
}

func newPageMetadata(total, count int, limit *int, offset int) pageMetadata {
	metadata := pageMetadata{Total: total, Count: count, Limit: limit, Offset: offset}
	metadata.HasMore = offset < total && count < total-offset
	if metadata.HasMore && count > 0 {
		next := offset + count
		metadata.NextOffset = &next
	}
	return metadata
}

func paginate[T any](items []T, limit *int, offset int) page[T] {
	start := min(offset, len(items))
	end := len(items)
	if limit != nil {
		end = start + min(*limit, end-start)
	}
	selected := append([]T{}, items[start:end]...)
	return page[T]{Items: selected, pageMetadata: newPageMetadata(len(items), len(selected), limit, offset)}
}

func nullableString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
func newShowMessageJSON(session core.SessionRow, message core.MessageRow) showMessageJSON {
	return showMessageJSON{REF: session.REF, MessageNumber: message.Number, Role: message.Role,
		Timestamp: nullableString(message.Timestamp), Text: message.Content, Blocks: message.Blocks,
		ParentREF: nullableString(session.ParentREF), RootREF: nullableString(session.RootREF)}
}

// writeJSON encodes v as indented JSON. HTML escaping is disabled so message
// content with <, >, & stays readable.
func writeJSON(w io.Writer, v any) error {
	return indentedJSONEncoder(w, "").Encode(v)
}

const jsonIndent = "  "

func indentedJSONEncoder(w io.Writer, prefix string) *json.Encoder {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent(prefix, jsonIndent)
	return enc
}

func writeSearchDetailJSON(w io.Writer, page searchDetailJSON) error {
	items := page.Items
	if len(items) == 0 {
		return writeJSON(w, page)
	}

	var envelope bytes.Buffer
	page.Items = items[:0]
	if err := writeJSON(&envelope, page); err != nil {
		return err
	}
	// Replace the first field's empty array so the envelope's tags and order stay in page.
	before, after, ok := strings.Cut(envelope.String(), "[]")
	if !ok {
		return fmt.Errorf("missing empty detail search items array")
	}
	if _, err := io.WriteString(w, before+"["); err != nil {
		return err
	}

	const itemIndent = jsonIndent + jsonIndent
	var item bytes.Buffer
	enc := indentedJSONEncoder(&item, itemIndent)
	for i, match := range items {
		item.Reset()
		if i > 0 {
			item.WriteByte(',')
		}
		item.WriteString("\n" + itemIndent)
		if err := enc.Encode(match); err != nil {
			return err
		}
		if _, err := w.Write(bytes.TrimSuffix(item.Bytes(), []byte("\n"))); err != nil {
			return err
		}
	}
	_, err := io.WriteString(w, "\n"+jsonIndent+"]"+after)
	return err
}
