package core

import (
	"fmt"

	"github.com/ryotapoi/somniloq/internal/ingest"
)

type storedSource struct {
	destination *Source
}

func (s storedSource) Scan(value any) error {
	id, ok := value.(string)
	if !ok {
		return fmt.Errorf("invalid stored source type %T", value)
	}
	source, ok := ingest.ParseSourceID(id)
	if !ok {
		return fmt.Errorf("unknown stored source ID %q", id)
	}
	*s.destination = source
	return nil
}
