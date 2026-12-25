package app

import (
	"iter"
	"slices"
	"strings"
	"testing"

	"github.com/protobuf-orm/protobuf-orm/graph"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// strangeKey is a key that is no field, edge or index.
type strangeKey struct{ graph.Elem }

func (strangeKey) Name() string { return "odd" }

type strangeEntity struct{ graph.Entity }

func (strangeEntity) FullName() protoreflect.FullName { return "t.Lot" }
func (strangeEntity) Keys() iter.Seq[graph.Elem] {
	return slices.Values([]graph.Elem{strangeKey{}})
}

// A kind of key the graph has and this generator does not know is an error
// that names it. It was a panic.
func TestAKeyOfAnUnknownKindIsAnError(t *testing.T) {
	_, err := refKeys(strangeEntity{})
	if err == nil || !strings.HasPrefix(err.Error(), "t.Lot.odd: ") {
		t.Errorf("err = %v, want one that names t.Lot.odd", err)
	}
}
