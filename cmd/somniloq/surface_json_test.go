package main

import (
	"go/types"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ryotapoi/somniloq/internal/conventions"
	"github.com/ryotapoi/somniloq/internal/testutil"
)

func TestJSONOutputGolden(t *testing.T) {
	surfaces := map[string]string{
		"projectsCmd":           "projects",
		"searchCmd":             "search (list)",
		"searchDetailCmd":       "search (detail)",
		"showCmd":               "show",
		"writeSearchDetailJSON": "search (detail)",
	}
	lines := make(map[string]bool)
	args, err := conventions.OutputArgumentsAcrossOS(".", surfaces, 1, "writeJSON", "writeSearchDetailJSON")
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range args {
		collectJSONType(t, lines, arg.Surface+" $", arg.Type, nil)
	}
	if !t.Failed() {
		got := strings.Join(slices.Sorted(maps.Keys(lines)), "\n") + "\n"
		testutil.CheckGolden(t, "testdata/json-output.golden", []byte(got), *updateGolden)
	}
}

func collectJSONType(t *testing.T, lines map[string]bool, path string, typ types.Type, ancestors []types.Type) {
	t.Helper()
	if slices.Contains(ancestors, typ) {
		t.Fatalf("%s: recursive JSON type %s", path, typ)
	}
	ancestors = append(ancestors, typ)

	switch shape := typ.Underlying().(type) {
	case *types.Pointer:
		lines[path+" null"] = true
		collectJSONType(t, lines, path, shape.Elem(), ancestors)
	case *types.Slice:
		lines[path+" null"] = true
		if elem, ok := shape.Elem().Underlying().(*types.Basic); ok && elem.Kind() == types.Uint8 {
			lines[path+" string"] = true
			return
		}
		lines[path+" array"] = true
		collectJSONType(t, lines, path+"[]", shape.Elem(), ancestors)
	case *types.Array:
		lines[path+" array"] = true
		collectJSONType(t, lines, path+"[]", shape.Elem(), ancestors)
	case *types.Struct:
		lines[path+" object"] = true
		fields := make(map[string]types.Type)
		collectJSONFields(t, fields, path, shape, nil)
		for name, field := range fields {
			collectJSONType(t, lines, path+"["+strconv.Quote(name)+"]", field, ancestors)
		}
	case *types.Basic:
		switch {
		case shape.Kind() == types.UntypedNil:
			lines[path+" null"] = true
		case shape.Info()&types.IsString != 0:
			lines[path+" string"] = true
		case shape.Info()&types.IsBoolean != 0:
			lines[path+" boolean"] = true
		case shape.Info()&(types.IsInteger|types.IsFloat) != 0:
			lines[path+" number"] = true
		default:
			t.Fatalf("%s: unsupported JSON type %s", path, typ)
		}
	default:
		t.Fatalf("%s: unsupported JSON type %s", path, typ)
	}
}

func collectJSONFields(t *testing.T, fields map[string]types.Type, path string, shape *types.Struct, ancestors []*types.Struct) {
	t.Helper()
	if slices.Contains(ancestors, shape) {
		t.Fatalf("%s: recursive embedded JSON fields", path)
	}
	ancestors = append(ancestors, shape)

	for i := 0; i < shape.NumFields(); i++ {
		field := shape.Field(i)
		underlying := field.Type().Underlying()
		if pointer, ok := underlying.(*types.Pointer); ok {
			underlying = pointer.Elem().Underlying()
		}
		embedded, embedsStruct := underlying.(*types.Struct)
		if !field.Exported() && (!field.Embedded() || !embedsStruct) {
			continue
		}
		tag := reflect.StructTag(shape.Tag(i)).Get("json")
		if tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if options != "" {
			t.Fatalf("%s: unsupported JSON tag %q on %s", path, tag, field.Name())
		}
		if name == "" && field.Embedded() && embedsStruct {
			collectJSONFields(t, fields, path, embedded, ancestors)
			continue
		}
		if name == "" {
			name = field.Name()
		}
		if _, exists := fields[name]; exists {
			t.Fatalf("%s: ambiguous JSON field %q", path, name)
		}
		fields[name] = field.Type()
	}
}
