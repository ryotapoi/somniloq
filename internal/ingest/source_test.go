package ingest

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/testutil"
)

func TestSourceTraitsGolden(t *testing.T) {
	var got strings.Builder
	for _, source := range Sources {
		fmt.Fprintf(&got, "%s cliName %s\n", source, source.CLIName())
		fmt.Fprintf(&got, "%s maxIdentityParts %d\n", source, source.traits().maxIdentityParts)
		fmt.Fprintf(&got, "%s parentRelation %s\n", source, source.ParentRelation())
		fmt.Fprintf(&got, "%s allowsCyclicParents %t\n", source, source.AllowsCyclicParents())
		fmt.Fprintf(&got, "%s countsSidechainBody %t\n", source, source.CountsSidechainBody())
		fmt.Fprintf(&got, "%s hasImportTransactionExtension %t\n", source, source.HasImportTransactionExtension())
	}
	testutil.CheckGolden(t, "testdata/source-traits.golden", []byte(got.String()), *updateGolden)
}

func TestSourceNamesDistinguishCLIAndStorage(t *testing.T) {
	for _, source := range Sources {
		id, name := string(source), source.CLIName()
		if got, ok := ParseSourceID(id); !ok || got != source {
			t.Errorf("ParseSourceID(%q) = %q, %t; want %q, true", id, got, ok, source)
		}
		if got, ok := ParseCLIName(name); !ok || got != source {
			t.Errorf("ParseCLIName(%q) = %q, %t; want %q, true", name, got, ok, source)
		}
		if id != name {
			if _, ok := ParseSourceID(name); ok {
				t.Errorf("ParseSourceID accepted CLI name %q", name)
			}
			if _, ok := ParseCLIName(id); ok {
				t.Errorf("ParseCLIName accepted stored ID %q", id)
			}
		}
	}
	for _, value := range []string{"", "all", "unknown"} {
		if _, ok := ParseSourceID(value); ok {
			t.Errorf("ParseSourceID accepted %q", value)
		}
		if _, ok := ParseCLIName(value); ok {
			t.Errorf("ParseCLIName accepted %q", value)
		}
	}
}
