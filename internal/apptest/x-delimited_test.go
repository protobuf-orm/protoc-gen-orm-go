package apptest_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
)

// A reference by a message of DELIMITED encoding, said on the field. The
// plugin crashed on such a key (`not implemented: group`), and once it did
// not, the constructor took the message by value and did not compile.
func TestRefByADelimitedMessage(t *testing.T) {
	seal := func(serial string) *apptest.Seal {
		return apptest.Seal_builder{Serial: serial}.Build()
	}
	at := time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC)

	t.Run("a unique field", func(t *testing.T) {
		row := apptest.Crate_builder{Seal: seal("a")}.Build()
		ref := apptest.CrateBySeal(seal("a"))
		if ref.WhichKey() != apptest.CrateRef_Seal_case || ref.GetSeal().GetSerial() != "a" {
			t.Fatalf("CrateBySeal set something else: %v", ref)
		}
		if !ref.Picks(row) {
			t.Error("a reference by the seal did not pick the row it names")
		}
		if apptest.CrateBySeal(seal("b")).Picks(row) {
			t.Error("it picked a row of another seal")
		}
		if got := row.Ref(); !proto.Equal(got, ref) {
			t.Errorf("the row's own reference = %v, want %v", got, ref)
		}
		if got := apptest.CrateGetBySeal(seal("a")).GetRef(); !proto.Equal(got, ref) {
			t.Errorf("the Get request names %v, want %v", got, ref)
		}
	})
	t.Run("a part of an index", func(t *testing.T) {
		row := apptest.Crate_builder{Dock: "x", ArrivedAt: timestamppb.New(at)}.Build()
		ref := apptest.CrateByArrival("x", timestamppb.New(at))
		if ref.WhichKey() != apptest.CrateRef_Arrival_case || !ref.GetArrival().GetArrivedAt().AsTime().Equal(at) {
			t.Fatalf("CrateByArrival set something else: %v", ref)
		}
		if !ref.Picks(row) {
			t.Error("a reference by the arrival did not pick the row it names")
		}
		if apptest.CrateByArrival("x", timestamppb.New(at.Add(time.Minute))).Picks(row) {
			t.Error("it picked a row of another time")
		}
		if got := row.Ref(); !proto.Equal(got, ref) {
			t.Errorf("the row's own reference = %v, want %v", got, ref)
		}
	})
}

// The same where the file says DELIMITED and no field does.
func TestRefByAMessageOfADelimitedFile(t *testing.T) {
	seal := apptest.Seal_builder{Serial: "a"}.Build()
	row := apptest.Pallet_builder{Seal: seal}.Build()
	ref := apptest.PalletBySeal(proto.CloneOf(seal))
	if ref.WhichKey() != apptest.PalletRef_Seal_case || !ref.Picks(row) || !proto.Equal(row.Ref(), ref) {
		t.Errorf("PalletBySeal = %v, and the row's own reference is %v", ref, row.Ref())
	}

	at := timestamppb.New(time.Date(2026, 10, 10, 9, 0, 0, 0, time.UTC))
	row = apptest.Pallet_builder{Dock: "x", PackedAt: at}.Build()
	ref = apptest.PalletByPacking("x", proto.CloneOf(at))
	if ref.WhichKey() != apptest.PalletRef_Packing_case || !ref.Picks(row) || !proto.Equal(row.Ref(), ref) {
		t.Errorf("PalletByPacking = %v, and the row's own reference is %v", ref, row.Ref())
	}
	if apptest.PalletByPacking("y", at).Picks(row) {
		t.Error("it picked a pallet at another dock")
	}
}
