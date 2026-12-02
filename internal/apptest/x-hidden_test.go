package apptest_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
)

// A hidden index is written to the schema but is not a way to name a row: the
// reference has no member for it and no message of its own, and nothing here
// is written for it. Lot's row is named by its visible index, `unit`, and by
// its key, and never by `batch`.
func TestAHiddenIndexNamesNothing(t *testing.T) {
	ref := apptest.File_apptest_lot_svc_g_proto.Messages().ByName("LotRef")
	if ref == nil {
		t.Fatal("the contract has no LotRef")
	}
	members := []string{}
	for i := range ref.Fields().Len() {
		members = append(members, string(ref.Fields().Get(i).Name()))
	}
	if len(members) != 2 || members[0] != "id" || members[1] != "unit" {
		t.Errorf("LotRef has %v, want [id unit]", members)
	}
	if apptest.File_apptest_lot_svc_g_proto.Messages().ByName("LotRefByBatch") != nil {
		t.Error("the contract has a LotRefByBatch")
	}

	// Named by the visible index where the key is not said.
	row := apptest.Lot_builder{Product: "p", Ordinal: 7, Batch: "b"}.Build()
	got := row.Ref()
	want := apptest.LotByUnit("p", 7)
	if !proto.Equal(got, want) {
		t.Errorf("Ref() = %v, want %v", got, want)
	}
	if !got.Picks(row) {
		t.Error("the row's Ref does not pick it")
	}
	if apptest.LotByUnit("p", 8).Picks(row) {
		t.Error("a Ref by another ordinal picks the row")
	}
	if !proto.Equal(apptest.LotGetByUnit("p", 7).GetRef(), want) {
		t.Error("LotGetByUnit does not ask by the unit")
	}

	// And by the key where it is.
	keyed := apptest.Lot_builder{Id: "a", Product: "p", Batch: "b"}.Build()
	if !proto.Equal(keyed.Ref(), apptest.LotById("a")) {
		t.Errorf("Ref() = %v, want the key's", keyed.Ref())
	}
}

// No constructor is written by the hidden index's name: `LotByBatch` and
// `LotGetByBatch` would name a message the contract does not have.
func TestAHiddenIndexHasNoConstructor(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "query.g.go", nil, 0)
	if err != nil {
		t.Fatalf("parse: %s", err)
	}
	funcs := map[string]bool{}
	for _, d := range f.Decls {
		if d, ok := d.(*ast.FuncDecl); ok && d.Recv == nil {
			funcs[d.Name.Name] = true
		}
	}
	for _, name := range []string{"LotByBatch", "LotGetByBatch"} {
		if funcs[name] {
			t.Errorf("%s is written", name)
		}
	}
	for _, name := range []string{"LotByUnit", "LotGetByUnit", "LotById", "LotGetById"} {
		if !funcs[name] {
			t.Errorf("%s is not written", name)
		}
	}
}
