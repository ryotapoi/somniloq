package conventions

import (
	"fmt"
	"go/types"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestImportTransactionMethodsGolden(t *testing.T) {
	if err := checkImportTransactionMethods("../ingest"); err != nil {
		t.Fatal(err)
	}
}

func TestImportTransactionMethodsGoldenViolationFixture(t *testing.T) {
	err := checkImportTransactionMethods("testdata/violations/import-transaction")
	if err == nil || !strings.Contains(err.Error(), "ingest.ImportTransaction gained LastCursorBodyNumber") ||
		!strings.Contains(err.Error(), "see cursoragent.ImportTransaction") {
		t.Fatalf("expected a diagnostic for an embedded source-specific method, got %v", err)
	}
}

func checkImportTransactionMethods(dir string) error {
	const golden = "testdata/import-transaction-methods.golden"
	want, err := os.ReadFile(golden)
	if err != nil {
		return err
	}
	list, err := listPackages(dir, false, ".")
	if err != nil {
		return err
	}
	if len(list.packages) != 1 {
		return fmt.Errorf("expected one package in %s, got %d", dir, len(list.packages))
	}
	source, err := list.load(list.packages[0])
	if err != nil {
		return err
	}
	obj, ok := source.pkg.Scope().Lookup("ImportTransaction").(*types.TypeName)
	if !ok || !types.IsInterface(obj.Type()) {
		return fmt.Errorf("%s: ImportTransaction must be an interface", dir)
	}
	var methods []string
	for method := range types.NewMethodSet(obj.Type()).Methods() {
		methods = append(methods, method.Obj().Name())
	}
	slices.Sort(methods)
	got := strings.Join(methods, "\n") + "\n"
	if got == string(want) {
		return nil
	}
	var changes []string
	expected := strings.Fields(string(want))
	for _, name := range methods {
		if !slices.Contains(expected, name) {
			changes = append(changes, "ingest.ImportTransaction gained "+name)
		}
	}
	for _, name := range expected {
		if !slices.Contains(methods, name) {
			changes = append(changes, "ingest.ImportTransaction lost "+name)
		}
	}
	return fmt.Errorf("%s differs\n%s\nwant:\n%s\ngot:\n%s\nThe shared transaction is source-neutral. Add source-specific writes to an interface in that source's package that embeds ingest.ImportTransaction (see cursoragent.ImportTransaction)", golden, strings.Join(changes, "\n"), want, got)
}
