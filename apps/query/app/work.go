package app

import (
	"context"
	"fmt"

	"github.com/protobuf-orm/protobuf-orm/graph"
	"github.com/protobuf-orm/protobuf-orm/graph/gogen"
	"github.com/protobuf-orm/protobuf-orm/ormpb"
	"github.com/protobuf-orm/protoc-gen-orm-go/internal/names"
	"github.com/protobuf-orm/protoc-gen-orm-go/internal/strs"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type work struct {
	// Qualified name of the identifier defined by this app, and the key it
	// was defined for.
	idents map[protogen.GoIdent]owner

	// What protoc-gen-go called the accessors of every message of the input.
	names *names.Lookup
}

func newWork(names *names.Lookup) *work {
	return &work{
		idents: map[protogen.GoIdent]owner{},
		names:  names,
	}
}

type fileWork struct {
	*protogen.GeneratedFile

	root   *work
	entity graph.Entity
	pkg    protogen.GoImportPath

	// The keys that name a row in the entity's reference; see [refKeys].
	keys []graph.Elem

	deferred []func()

	// The first name that could not be answered; see [fileWork.field].
	err error
}

func (w *work) newFileWork(file *protogen.GeneratedFile, entity graph.Entity) *fileWork {
	return &fileWork{
		GeneratedFile: file,

		root:   w,
		entity: entity,
		pkg:    gogen.MustGetGoImportPath(entity.Descriptor().ParentFile()),

		deferred: []func(){},
	}
}

func (w *fileWork) Pf(format string, a ...any) {
	fmt.Fprintf(w, format, a...)
}

// owner is the key a helper is written for. The kind is part of it, since a
// unique field and a unique index of one entity are two keys even where they
// are called the same.
type owner struct {
	entity protoreflect.FullName
	kind   string // "key", "unique field" or "unique index"
	name   string
}

func (o owner) String() string { return o.kind + " " + o.name }

func (w *fileWork) ownerOf(p graph.Elem) owner {
	o := owner{entity: w.entity.FullName(), name: p.Name()}
	switch p := p.(type) {
	case graph.Index:
		o.kind = "unique index"
	case graph.Prop:
		o.kind = "unique field"
		if p.FullName() == w.entity.Key().FullName() {
			o.kind = "key"
		}
	}
	return o
}

// define has `f` write the helper `name` for the key `p`, once: a helper is
// asked for by whatever calls it as well as by [work.run], so the same key
// asking again is answered with what is there.
//
// Another key asking for the name is refused, both named. A helper's name is
// its entity's, `By` or `GetBy`, and its key's in camel case, put together, so
// two keys can come to one name: the key `x` of User, for its GetBy, and of
// UserGet, for its By; or a field `serial` and an index `Serial`. The second
// was taken for the first asked again and dropped, and what called it called
// the first's. Neither is written under another name instead: these names are
// what an app calls, and one that depends on what else is in the schema moves
// when something is added to it.
func (w *fileWork) define(name string, p graph.Elem, f func()) protogen.GoIdent {
	ident := w.pkg.Ident(name)
	now := w.ownerOf(p)
	if was, ok := w.root.idents[ident]; ok {
		if was != now {
			w.fail(clash(name, was, now))
		}
		return ident
	}

	w.deferred = append(w.deferred, f)
	w.root.idents[ident] = now
	return ident
}

// clash is the error for the helper `name` of the key `now`, which is that of
// the key `was` already. It does not say the entity of `now`, which is said
// for every error of an entity; see [App.Run].
func clash(name string, was owner, now owner) error {
	if was.entity != now.entity {
		return fmt.Errorf("%s, the helper for its %s, is the helper for the %s of %s already; name one of the entities, or one of the two keys, otherwise",
			name, now, was, was.entity)
	}

	// What costs the least to change: an index's name is no field of the
	// entity, and the key is what other tables hold.
	rename := "one of them"
	switch {
	case was.kind == now.kind:
	case was.kind == "unique index" || now.kind == "unique index":
		rename = "the index"
	default:
		rename = "the unique field"
	}
	return fmt.Errorf("%s, the helper for its %s, is the helper for its %s already; name %s otherwise",
		name, now, was, rename)
}

func (w *fileWork) useGoTypeOf(p graph.Prop) string {
	return gogen.GoTypeOf(p, w.QualifiedGoIdent)
}

func (w *fileWork) useGoType(d protoreflect.FieldDescriptor, t ormpb.Type) string {
	return gogen.GoType(d, t, w.QualifiedGoIdent)
}

// msg is the full name of a message protoc-gen-orm-service writes for the
// entity: its name with `suffix` after it, in the entity's package.
func (w *fileWork) msg(suffix string) protoreflect.FullName {
	return w.entity.FullName().Parent().Append(protoreflect.Name(w.entity.Name() + suffix))
}

// field is the field `name` of the message `msg`, or nil where what is
// written for it is written the way it always was.
//
// That is where the message is a contract and is not among the input, or is
// and has no such field: protoc-gen-orm-service writes the contracts in the
// same run as this, and the plugins of one run read the input as it was when
// it started, so the contracts this reads are the ones of the run before (see
// .github/workflows/ci.yml). On the first run of a new entity there are none,
// and on the first run after a key is added the reference has no field for it
// yet. What is written then names what does not exist yet and is written again
// by the next run, which reads the contracts this one wrote; failing instead
// would fail every run, since a failed run writes no contract either.
//
// The entity's own message is not written by this run, so a field of it that
// is not there is an error, and it names both.
func (w *fileWork) field(msg protoreflect.FullName, name string) *protogen.Field {
	f, err := w.root.names.Field(msg, protoreflect.Name(name))
	if err != nil && msg == w.entity.FullName() {
		w.fail(err)
	}
	return f
}

func (w *fileWork) fail(err error) {
	if w.err == nil {
		w.err = err
	}
}

// accessor is the name of the accessor `method` -- Get, Set, Has or Clear --
// of the field `name` of `msg`, as protoc-gen-go wrote it; or, where [field]
// has none to ask, as this wrote it before it asked.
func (w *fileWork) accessor(msg protoreflect.FullName, name string, method string) string {
	f := w.field(msg, name)
	if f == nil {
		return method + strs.GoCamelCase(name)
	}
	v, err := names.Method(f, method)
	if err != nil {
		w.fail(err)
	}
	return v
}

func (w *fileWork) get(msg protoreflect.FullName, name string) string {
	return w.accessor(msg, name, "Get")
}

func (w *fileWork) set(msg protoreflect.FullName, name string) string {
	return w.accessor(msg, name, "Set")
}

// builderField is the name of the field `name` of `msg` in its `_builder`.
func (w *fileWork) builderField(msg protoreflect.FullName, name string) string {
	f := w.field(msg, name)
	if f == nil {
		return strs.GoCamelCase(name)
	}
	return f.BuilderFieldName()
}

// which is the name of the method that says which field of the oneof `name`
// of `msg` is set.
func (w *fileWork) which(msg protoreflect.FullName, name string) string {
	// Always a contract's, whose oneof is there whenever the message is; see
	// [fileWork.field].
	o, _ := w.root.names.Oneof(msg, protoreflect.Name(name))
	if o == nil {
		return "Which" + strs.GoCamelCase(name)
	}
	v, err := names.Which(o)
	if err != nil {
		w.fail(err)
	}
	return v
}

// caseOf is the name of the constant that says the field `name` of a oneof of
// `msg` is the one set.
func (w *fileWork) caseOf(msg protoreflect.FullName, name string) string {
	f := w.field(msg, name)
	if f == nil {
		return string(msg.Name()) + "_" + strs.GoCamelCase(name) + "_case"
	}
	return names.Case(f)
}

// refKeys answers the keys that are a member of the entity's reference, in
// the order the entity has them: [graph.Entity.Keys] less the hidden indexes.
// It is the set protoc-gen-orm-service writes the reference from, and read the
// way it reads it, so that what this writes for a key -- `Ref`, `Picks`, the
// `By…` and `GetBy…` constructors -- is written for the members the reference
// has and for no other. A hidden index is written to the schema but is not a
// way to name a row: it has no member and no `RefBy…` message, and so nothing
// here either.
//
// A unique edge is refused, as protoc-gen-orm-service refuses it: neither
// writes an edge as a way to name a row. It was a panic here.
func refKeys(entity graph.Entity) ([]graph.Elem, error) {
	vs := []graph.Elem{}
	for p := range entity.Keys() {
		switch p := p.(type) {
		case graph.Field:
		case graph.Edge:
			return nil, fmt.Errorf("%s.%s: the edge is unique, and this generator does not write an edge as a way to name a row", entity.FullName(), p.Name())
		case graph.Index:
			if p.IsHidden() {
				continue
			}
		default:
			// No schema reaches this: a kind of key the graph has learned of
			// and this has not. What is written from the keys may take them to
			// be a field or an index, since nothing else gets past here.
			return nil, fmt.Errorf("%s.%s: the key is a %T, which this generator does not know how to write", entity.FullName(), p.Name(), p)
		}
		vs = append(vs, p)
	}
	return vs, nil
}

// run writes the helpers of `entity`, whose reference has the members `keys`;
// see [refKeys].
func (w *work) run(ctx context.Context, gf *protogen.GeneratedFile, entity graph.Entity, keys []graph.Elem) error {
	fw := w.newFileWork(gf, entity)
	fw.keys = keys

	// What answers or takes a GetRequest, or its Select, is written only
	// where there is a Get: protoc-gen-orm-service writes those messages for
	// the Get and for nothing else. An entity with writes and no Get still
	// has its Ref, and what a Ref is enough for.
	get := entity.Rpcs().HasGet()
	if get {
		fw.xRefRcvPick()
	}
	fw.xRcvRef()
	if get {
		fw.xRcvPick()
	}
	fw.xRcvPicks()
	if get {
		fw.xRcvWithSelect()
	}
	for _, p := range fw.keys {
		switch p := p.(type) {
		case graph.Field:
			fw.xFnRefByField(p)
			if get {
				fw.xFnGetByField(p)
			}

		case graph.Index:
			fw.xFnRefByIndex(p)
			if get {
				fw.xFnGetByIndex(p)
			}

		default:
			panic("unknown type of graph prop")
		}
	}

	for _, f := range fw.deferred {
		f()
	}
	return fw.err
}
