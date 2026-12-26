package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/protobuf-orm/protobuf-orm/graph"
	"github.com/protobuf-orm/protoc-gen-orm-go/internal/strs"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// argType is the type a constructor takes for one prop of a reference: what
// the reference's setter takes, since that is where the argument goes.
//
// `useGoType` with the decayed type answers with the wire's type -- `[]byte`
// for a uuid -- and names a message without its pointer, so a message-typed
// field is given one here, the way an edge is given `*…Ref`. A timestamp in an
// index was the first to reach this, and the constructor did not compile.
//
// A message of DELIMITED encoding is of the kind of a group and not of a
// message, whether the field says so or its file does; its Go type is the
// message's all the same.
func (w *fileWork) argType(p graph.Prop) string {
	t := w.useGoType(p.Descriptor(), p.Type().Decay())
	if _, ok := p.(graph.Edge); ok {
		return "*" + t + "Ref"
	}
	switch d := p.Descriptor(); d.Kind() {
	case protoreflect.MessageKind, protoreflect.GroupKind:
		if !d.IsMap() {
			return "*" + t
		}
	}

	return t
}

func (w *fileWork) xFnRefByField(p graph.Field) protogen.GoIdent {
	name_x := w.entity.Name()
	name_p := strs.GoCamelCase(p.Name())
	name := name_x + "By" + name_p

	return w.define(name, p, func() {
		x_ref := name_x + "Ref"

		w.P("func ", name, " (v ", w.argType(p), ") ", "*"+x_ref, " {")
		w.P("	x := &", x_ref, "{}")
		w.P("	x." + w.set(w.msg("Ref"), p.Name()) + "(v)")
		w.P("	return x")
		w.P("}")
		w.P("")
	})
}

func (w *fileWork) xFnGetByField(p graph.Field) protogen.GoIdent {
	name_x := w.entity.Name()
	name_p := strs.GoCamelCase(p.Name())
	name := name_x + "GetBy" + name_p

	return w.define(name, p, func() {
		x_get := name_x + "GetRequest"

		w.P("func ", name, "(v ", w.argType(p), ") ", "*"+x_get, " {")
		w.P("	return ", x_get+"_builder", "{", w.builderField(w.msg("GetRequest"), "ref"), ": ", w.xFnRefByField(p).GoName, "(v)}.Build()")
		w.P("}")
		w.P("")
	})
}

// xFnRefByIndex writes `<E>By<Index>`, which takes a part of the index each,
// in its order, and answers a reference by it. A parameter is named after its
// part, the way [nameParams] decides.
func (w *fileWork) xFnRefByIndex(p graph.Index) protogen.GoIdent {
	name_x := w.entity.Name()
	name_p := strs.GoCamelCase(p.Name())
	name := name_x + "By" + name_p

	return w.define(name, p, func() {
		x_ref := name_x + "Ref"
		m_by := w.msg("RefBy" + name_p)

		props := slices.Collect(p.Props())
		want := []string{}
		types := []string{}
		for _, p := range props {
			want = append(want, p.Name())
			types = append(types, w.argType(p))
		}

		body := func(n fnNames) string {
			x := n.local("x")
			var b strings.Builder
			fmt.Fprintf(&b, "\t%s := &%s{}\n", x, x_ref+"By"+name_p)
			for i, p := range props {
				fmt.Fprintf(&b, "\t%s.%s(%s)\n", x, w.set(m_by, p.Name()), n.params[i])
			}
			fmt.Fprintf(&b, "\treturn %s{%s: %s}.Build()", x_ref+"_builder", w.builderField(w.msg("Ref"), p.Name()), x)
			return b.String()
		}
		n := nameParams(want, body)
		w.P("func ", name, "(", params(n, types), ") ", "*"+x_ref, " {")
		w.P(body(n))
		w.P("}")
		w.P("")
	})
}

// xFnGetByIndex writes `<E>GetBy<Index>`, which takes what `<E>By<Index>`
// takes and asks for the row it names.
func (w *fileWork) xFnGetByIndex(p graph.Index) protogen.GoIdent {
	name_x := w.entity.Name()
	name_p := strs.GoCamelCase(p.Name())
	name := name_x + "GetBy" + name_p

	return w.define(name, p, func() {
		x_get := name_x + "GetRequest"

		want := []string{}
		types := []string{}
		for p := range p.Props() {
			// The same type the constructor this calls takes; see
			// [fileWork.argType]. `useGoTypeOf` answers with what the column
			// is -- `uuid.UUID` for a uuid -- and the constructor takes what
			// the setter takes, which is `[]byte`. The two disagreeing meant
			// this function did not compile, which only an index holding a
			// uuid could reach.
			want = append(want, p.Name())
			types = append(types, w.argType(p))
		}

		body := func(n fnNames) string {
			return fmt.Sprintf("\treturn %s{%s: %s(%s)}.Build()",
				x_get+"_builder", w.builderField(w.msg("GetRequest"), "ref"), w.xFnRefByIndex(p).GoName, strings.Join(n.params, ", "))
		}
		n := nameParams(want, body)
		w.P("func ", name, "(", params(n, types), ") ", "*"+x_get, " {")
		w.P(body(n))
		w.P("}")
		w.P("")
	})
}

// params is the parameter list of the names `n` and the types `types`.
func params(n fnNames, types []string) string {
	vs := make([]string, len(types))
	for i, t := range types {
		vs[i] = n.params[i] + " " + t
	}
	return strings.Join(vs, ", ")
}
