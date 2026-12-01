package apptest_test

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
)

// A unique index may hold a bool (#3). `Ref` wrote no condition for one, so
// the condition it wrote for the index did not parse; and a false is a value,
// so a reference by such an index must carry it rather than drop it as unset.

func TestRefByAnIndexWithABool(t *testing.T) {
	for _, development := range []bool{false, true} {
		ref := apptest.ArtifactByUnit("p", development, 3)
		if ref.WhichKey() != apptest.ArtifactRef_Unit_case {
			t.Fatalf("a reference by (product, development, ordinal) is not by it: %v", ref)
		}

		// What it was given, the false included, and set rather than left
		// unset: a reference by an index names a row by every field of it.
		unit := ref.GetUnit()
		if unit.GetProduct() != "p" || unit.GetDevelopment() != development || unit.GetOrdinal() != 3 {
			t.Errorf("a reference by (p, %v, 3) holds %v", development, unit)
		}
		if !unit.HasDevelopment() {
			t.Errorf("a reference by (p, %v, 3) holds no development", development)
		}

		// And it goes over the wire as one.
		b, err := proto.Marshal(ref)
		if err != nil {
			t.Fatalf("marshal: %s", err)
		}
		got := &apptest.ArtifactRef{}
		if err := proto.Unmarshal(b, got); err != nil {
			t.Fatalf("unmarshal: %s", err)
		}
		if !got.GetUnit().HasDevelopment() || got.GetUnit().GetDevelopment() != development {
			t.Errorf("a reference by (p, %v, 3) is read back as %v", development, got.GetUnit())
		}

		if got := apptest.ArtifactGetByUnit("p", development, 3).GetRef().GetUnit(); !proto.Equal(got, unit) {
			t.Errorf("the Get request by (p, %v, 3) holds %v", development, got)
		}
	}
}

func TestARowIsNamedByAnIndexWithAFalseInIt(t *testing.T) {
	// The release and the development unit of one ordinal are two rows.
	release := apptest.Artifact_builder{Product: new("p"), Development: false, Ordinal: new(int32(3))}.Build()
	development := apptest.Artifact_builder{Product: new("p"), Development: true, Ordinal: new(int32(3))}.Build()

	// `development` has no presence, so a row always holds one, and a false
	// does not stop the row from being named by the index.
	ref := release.Ref()
	if ref.WhichKey() != apptest.ArtifactRef_Unit_case {
		t.Fatalf("a row with a false in its index is not named by it: %v", ref)
	}
	if ref.GetUnit().GetDevelopment() || !ref.GetUnit().HasDevelopment() {
		t.Errorf("the reference of a release unit holds %v", ref.GetUnit())
	}
	if !ref.Picks(release) {
		t.Error("a release unit's own reference does not pick it")
	}
	if ref.Picks(development) {
		t.Error("a release unit's reference picks the development unit")
	}
	if !development.Ref().Picks(development) || development.Ref().Picks(release) {
		t.Error("a development unit's reference does not pick it alone")
	}
	if got := release.Pick().GetRef(); !got.Picks(release) {
		t.Errorf("a release unit's Get request holds %v", got)
	}
}

// `pinned` has presence: a row that says nothing of it is not named by the
// index, and one that says false is.
func TestAnIndexWithABoolThatHasPresence(t *testing.T) {
	unsaid := apptest.Artifact_builder{Product: new("p")}.Build()
	if ref := unsaid.Ref(); ref != nil {
		t.Errorf("a row that says nothing of pinned is named by %v", ref)
	}

	unpinned := apptest.Artifact_builder{Product: new("p"), Pinned: new(false)}.Build()
	ref := unpinned.Ref()
	if ref.WhichKey() != apptest.ArtifactRef_Pin_case {
		t.Fatalf("a row that is not pinned is not named by (pinned, product): %v", ref)
	}
	if pin := ref.GetPin(); pin.GetPinned() || !pin.HasPinned() || pin.GetProduct() != "p" {
		t.Errorf("the reference of a row that is not pinned holds %v", pin)
	}
	if !ref.Picks(unpinned) {
		t.Error("its own reference does not pick it")
	}

	pinned := apptest.Artifact_builder{Product: new("p"), Pinned: new(true)}.Build()
	if ref.Picks(pinned) || !apptest.ArtifactByPin(true, "p").Picks(pinned) {
		t.Error("a reference by pinned does not tell true from false")
	}
}
