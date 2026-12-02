package apptest_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
)

// An integer in an index of more than one field is a value at zero (#8). `Ref`
// asked it for `!= 0`, so a unit with ordinal 0 was not named by the index
// that finds it. An integer that is the whole key still is not a key at zero.

func TestARowIsNamedByAnIndexWithAZeroInIt(t *testing.T) {
	for _, ordinal := range []int32{0, 3} {
		for _, development := range []bool{false, true} {
			row := apptest.Artifact_builder{Product: new("p"), Development: development, Ordinal: new(ordinal)}.Build()

			ref := row.Ref()
			if ref.WhichKey() != apptest.ArtifactRef_Unit_case {
				t.Fatalf("a unit with ordinal %d is not named by (product, development, ordinal): %v", ordinal, ref)
			}
			unit := ref.GetUnit()
			if unit.GetProduct() != "p" || unit.GetDevelopment() != development || unit.GetOrdinal() != ordinal || !unit.HasOrdinal() {
				t.Errorf("the reference of (p, %v, %d) holds %v", development, ordinal, unit)
			}
			if !ref.Picks(row) {
				t.Errorf("the reference of (p, %v, %d) does not pick it", development, ordinal)
			}

			// It goes over the wire with the zero in it.
			b, err := proto.Marshal(ref)
			if err != nil {
				t.Fatalf("marshal: %s", err)
			}
			got := &apptest.ArtifactRef{}
			if err := proto.Unmarshal(b, got); err != nil {
				t.Fatalf("unmarshal: %s", err)
			}
			if !got.GetUnit().HasOrdinal() || got.GetUnit().GetOrdinal() != ordinal {
				t.Errorf("the reference of (p, %v, %d) is read back as %v", development, ordinal, got.GetUnit())
			}
		}
	}

	// Ordinal 0 and ordinal 3 are two rows.
	zero := apptest.Artifact_builder{Product: new("p"), Ordinal: new(int32(0))}.Build()
	three := apptest.Artifact_builder{Product: new("p"), Ordinal: new(int32(3))}.Build()
	if zero.Ref().Picks(three) || three.Ref().Picks(zero) {
		t.Error("a reference by ordinal does not tell 0 from 3")
	}
}

// `ordinal` has presence: a row that says nothing of it is not named by the
// index, as one that says nothing of `pinned` is not named by `pin`.
func TestAnIndexWithAnIntegerThatHasPresence(t *testing.T) {
	unsaid := apptest.Artifact_builder{Product: new("p"), Development: true}.Build()
	if ref := unsaid.Ref(); ref != nil {
		t.Errorf("a row that says nothing of ordinal is named by %v", ref)
	}
}

// `revision` has no presence, so a row always holds one, and the label says
// whether the index is set.
func TestAnIndexWithAnIntegerThatHasNoPresence(t *testing.T) {
	for _, revision := range []uint32{0, 2} {
		row := apptest.Artifact_builder{Label: new("l"), Revision: revision}.Build()
		ref := row.Ref()
		if ref.WhichKey() != apptest.ArtifactRef_Revision_case {
			t.Fatalf("revision %d of a label is not named by (revision, label): %v", revision, ref)
		}
		if got := ref.GetRevision(); got.GetRevision() != revision || !got.HasRevision() || got.GetLabel() != "l" {
			t.Errorf("the reference of (%d, l) holds %v", revision, got)
		}
		if !ref.Picks(row) {
			t.Errorf("the reference of (%d, l) does not pick it", revision)
		}
	}

	if ref := (apptest.Artifact_builder{Revision: 2}).Build().Ref(); ref != nil {
		t.Errorf("a row with no label is named by %v", ref)
	}
}

// A unique integer by itself, and an index of one integer, have no other part
// to say the key is meant: at zero they are not a key, though `serial` and
// `slot` both have presence.
func TestAnIntegerThatIsTheWholeKeyIsNotAKeyAtZero(t *testing.T) {
	if ref := (apptest.Artifact_builder{Serial: new(int64(0))}).Build().Ref(); ref != nil {
		t.Errorf("a row with serial 0 is named by %v", ref)
	}
	if ref := (apptest.Artifact_builder{Slot: new(int32(0))}).Build().Ref(); ref != nil {
		t.Errorf("a row with slot 0 is named by %v", ref)
	}

	if ref := (apptest.Artifact_builder{Serial: new(int64(7))}).Build().Ref(); ref.WhichKey() != apptest.ArtifactRef_Serial_case || ref.GetSerial() != 7 {
		t.Errorf("a row with serial 7 is named by %v", ref)
	}
	if ref := (apptest.Artifact_builder{Slot: new(int32(7))}).Build().Ref(); ref.WhichKey() != apptest.ArtifactRef_Slot_case || ref.GetSlot().GetSlot() != 7 {
		t.Errorf("a row with slot 7 is named by %v", ref)
	}
}

// A float in an index beside a part that decides is a value at zero, as an
// integer is.
func TestAnIndexWithAFloatAtZero(t *testing.T) {
	for _, weight := range []float64{0, 1.5} {
		row := apptest.Artifact_builder{Batch: new("b"), Weight: weight}.Build()
		ref := row.Ref()
		if ref.WhichKey() != apptest.ArtifactRef_Load_case {
			t.Fatalf("a row of weight %v is not named by (weight, batch): %v", weight, ref)
		}
		if got := ref.GetLoad(); got.GetWeight() != weight || !got.HasWeight() || got.GetBatch() != "b" {
			t.Errorf("the reference of (%v, b) holds %v", weight, got)
		}
		if !ref.Picks(row) {
			t.Errorf("the reference of (%v, b) does not pick it", weight)
		}
	}
}

// An index none of whose parts can say it is set is set when any part is not
// its zero: an empty message names nothing by it, and so neither does the row
// at its zeros, which only presence could tell from an empty message.
func TestAnIndexWithNoPartThatSaysItIsSet(t *testing.T) {
	if ref := (&apptest.Artifact{}).Ref(); ref != nil {
		t.Errorf("an empty message is named by %v", ref)
	}

	for _, c := range [][2]uint32{{0, 5}, {5, 0}, {5, 5}} {
		row := apptest.Artifact_builder{Column: c[0], Row: c[1]}.Build()
		ref := row.Ref()
		if ref.WhichKey() != apptest.ArtifactRef_Cell_case {
			t.Fatalf("the row at %v is not named by (column, row): %v", c, ref)
		}
		if got := ref.GetCell(); got.GetColumn() != c[0] || got.GetRow() != c[1] || !got.HasColumn() || !got.HasRow() {
			t.Errorf("the reference of the row at %v holds %v", c, got)
		}
		if !ref.Picks(row) {
			t.Errorf("the reference of the row at %v does not pick it", c)
		}
	}
	if ref := (apptest.Artifact_builder{Column: 0, Row: 0}).Build().Ref(); ref != nil {
		t.Errorf("the row at (0, 0) is named by %v", ref)
	}

	for _, c := range [][2]bool{{false, true}, {true, false}, {true, true}} {
		row := apptest.Artifact_builder{Archived: c[0], Locked: c[1]}.Build()
		ref := row.Ref()
		if ref.WhichKey() != apptest.ArtifactRef_State_case {
			t.Fatalf("the row at %v is not named by (archived, locked): %v", c, ref)
		}
		if got := ref.GetState(); got.GetArchived() != c[0] || got.GetLocked() != c[1] {
			t.Errorf("the reference of the row at %v holds %v", c, got)
		}
		if !ref.Picks(row) {
			t.Errorf("the reference of the row at %v does not pick it", c)
		}
	}
	if ref := (apptest.Artifact_builder{Archived: false, Locked: false}).Build().Ref(); ref != nil {
		t.Errorf("the row at (false, false) is named by %v", ref)
	}
}

// A unique bool by itself, without presence, is a key only when it is true,
// as a lone integer is one only when it is not zero.
func TestALoneBoolWithoutPresenceIsAKeyWhenTrue(t *testing.T) {
	if ref := (&apptest.Artifact{}).Ref(); ref != nil {
		t.Errorf("an empty message is named by %v", ref)
	}

	row := apptest.Artifact_builder{Primary: true}.Build()
	ref := row.Ref()
	if ref.WhichKey() != apptest.ArtifactRef_Primary_case || !ref.GetPrimary() {
		t.Fatalf("a primary row is named by %v", ref)
	}
	if !ref.Picks(row) {
		t.Error("a primary row's reference does not pick it")
	}
}
