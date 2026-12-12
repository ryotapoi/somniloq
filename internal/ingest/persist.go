package ingest

import (
	"fmt"
	"strings"
)

func PersistMessage(tx ImportTransaction, record *NormalizedRecord) error {
	if err := tx.UpsertSession(record.Session); err != nil {
		return fmt.Errorf("upsert session: %w", err)
	}
	if strings.TrimSpace(record.Message.Content) == "" {
		return nil
	}
	if err := tx.InsertMessage(record.Message); err != nil {
		return fmt.Errorf("insert message: %w", err)
	}
	return nil
}
