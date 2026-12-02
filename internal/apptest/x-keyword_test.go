package apptest_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
)

// Spool's reel is over parts named `x`, `type`, `range` and `default`, which
// are what the constructors name their parameters after. `SpoolByReel` did
// not compile, and a keyword was not Go at all; each now names the row it was
// given, and the row's own reference is the same one.
func TestARefByPartsNamedAsGoNamesItsOwn(t *testing.T) {
	tenant := apptest.Tenant_builder{Id: []byte("t1")}.Build()
	row := apptest.Spool_builder{X: "x1", Type: "t1", Range: "r1", Default: tenant}.Build()

	ref := apptest.SpoolByReel("x1", "t1", "r1", apptest.TenantById([]byte("t1")))
	if ref.WhichKey() != apptest.SpoolRef_Reel_case {
		t.Fatalf("a reference by the reel is not by the reel: %v", ref)
	}
	by := ref.GetReel()
	if by.GetX() != "x1" || by.GetType() != "t1" || by.GetRange() != "r1" || !proto.Equal(by.GetDefault(), apptest.TenantById([]byte("t1"))) {
		t.Errorf("a reference by the reel holds %v", by)
	}
	if !ref.Picks(row) {
		t.Error("a reference by the reel did not pick the row it names")
	}
	if apptest.SpoolByReel("x1", "t2", "r1", apptest.TenantById([]byte("t1"))).Picks(row) {
		t.Error("a reference by another type picked the row")
	}
	if !proto.Equal(apptest.SpoolGetByReel("x1", "t1", "r1", apptest.TenantById([]byte("t1"))).GetRef(), ref) {
		t.Error("SpoolGetByReel does not ask by the reel")
	}
	if !proto.Equal(row.Ref(), ref) {
		t.Errorf("Ref() = %v, want %v", row.Ref(), ref)
	}
}
