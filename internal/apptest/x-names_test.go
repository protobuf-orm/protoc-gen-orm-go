package apptest_test

import (
	"testing"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
)

// Artifact's keys are `build`, whose accessors protoc-gen-go names
// `GetBuild_` and `SetBuild_` and whose builder field is `Build_`, and
// `get_label`, whose getter is `GetGetLabel`. The helpers called them by
// their camel case, so this package did not compile; each of them now builds
// what it was given and gives it back.

func TestRefByAFieldNamedBuild(t *testing.T) {
	row := apptest.Artifact_builder{Build_: new("b1"), Label: new("l1")}.Build()

	ref := apptest.ArtifactByBuild("b1")
	if ref.WhichKey() != apptest.ArtifactRef_Build_case {
		t.Fatalf("a reference by build is not by build: %v", ref)
	}
	if got := ref.GetBuild_().GetBuild_(); got != "b1" {
		t.Errorf("a reference by build holds %q, want b1", got)
	}
	if !ref.Picks(row) {
		t.Error("a reference by build did not pick the row it names")
	}
	if apptest.ArtifactByBuild("b2").Picks(row) {
		t.Error("a reference by another build picked the row")
	}

	if got := apptest.ArtifactGetByBuild("b1").GetRef(); got.GetBuild_().GetBuild_() != "b1" {
		t.Errorf("the Get request by build holds %v", got)
	}
	if got := ref.Pick().GetRef(); got != ref {
		t.Error("a reference's Get request holds another reference")
	}

	// A row with nothing but a build is named by it.
	own := row.Ref()
	if own.WhichKey() != apptest.ArtifactRef_Build_case || own.GetBuild_().GetBuild_() != "b1" {
		t.Fatalf("a row with only a build is not named by it: %v", own)
	}
	if !own.Picks(row) {
		t.Error("a row's own reference does not pick it")
	}
	if got := row.Pick().GetRef(); got.GetBuild_().GetBuild_() != "b1" {
		t.Errorf("a row's Get request holds %v", got)
	}
}

func TestRefByAFieldNamedGetLabel(t *testing.T) {
	row := apptest.Artifact_builder{Build_: new("b1"), Label: new("l1"), GetLabel: new("g1")}.Build()

	ref := apptest.ArtifactByGetLabel("g1")
	if ref.WhichKey() != apptest.ArtifactRef_GetLabel_case {
		t.Fatalf("a reference by get_label is not by get_label: %v", ref)
	}
	if got := ref.GetGetLabel(); got != "g1" {
		t.Errorf("a reference by get_label holds %q, want g1", got)
	}
	if !ref.Picks(row) {
		t.Error("a reference by get_label did not pick the row it names")
	}
	if apptest.ArtifactByGetLabel("l1").Picks(row) {
		t.Error("a reference by the label picked the row: it compared the wrong field")
	}

	if got := apptest.ArtifactGetByGetLabel("g1").GetRef(); got.GetGetLabel() != "g1" {
		t.Errorf("the Get request by get_label holds %v", got)
	}

	// get_label comes before the index on build, so a row with both is named
	// by it.
	own := row.Ref()
	if own.WhichKey() != apptest.ArtifactRef_GetLabel_case || own.GetGetLabel() != "g1" {
		t.Fatalf("a row with a get_label is not named by it: %v", own)
	}
	if !own.Picks(row) {
		t.Error("a row's own reference does not pick it")
	}
}

func TestWithSelectOfArtifact(t *testing.T) {
	req := apptest.ArtifactGetByBuild("b1").WithSelect(func(s *apptest.ArtifactSelect) {
		s.SetBuild_(true)
		s.SetGetLabel(true)
	})
	if s := req.GetSelect(); !s.GetBuild_() || !s.GetGetLabel() || s.GetLabel() {
		t.Errorf("select = %v, want build and get_label", s)
	}
}
