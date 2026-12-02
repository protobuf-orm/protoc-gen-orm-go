package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/protobuf-orm/protobuf-orm/graph"
	"github.com/protobuf-orm/protobuf-orm/ormpb"
	"github.com/protobuf-orm/protoc-gen-orm-go/internal/strs"
	"google.golang.org/protobuf/compiler/protogen"
)

// protoEqual is how a message-typed field is compared; see [fileWork.xRcvPicks].
var protoEqual = protogen.GoImportPath("google.golang.org/protobuf/proto").Ident("Equal")

func (w *fileWork) xRefRcvPick() {
	name_x := w.entity.Name()
	x_get := name_x + "GetRequest"

	w.P("func (x ", "*"+name_x+"Ref", ") Pick() ", "*"+x_get, "{")
	w.P("	return ", x_get+"_builder", "{", w.builderField(w.msg("GetRequest"), "ref"), ": x}.Build()")
	w.P("}")
	w.P("")
}

func (w *fileWork) xRcvRef() {
	name_x := w.entity.Name()

	w.P("func (x ", "*"+name_x, ") Ref() ", "*"+name_x+"Ref", " {")
	for p := range w.entity.Keys() {
		name_p := strs.GoCamelCase(p.Name())

		switch p := p.(type) {
		case (graph.Field):
			u := "x." + w.get(w.entity.FullName(), p.Name()) + "()"
			w.P("	if v := ", u, "; ", w.present(p, "v", true), " {")
			w.P("		return ", w.xFnRefByField(p), "(v)")
			w.P("	}")

		case (graph.Edge):
			panic("pick for edge not implemented")

		case (graph.Index):
			w.P("	{")
			alone := len(slices.Collect(p.Props())) == 1
			i := 0
			for p := range p.Props() {
				i++
				v := fmt.Sprintf("v%d", i)
				w.P("		", v, " := ", "x."+w.get(w.entity.FullName(), p.Name()), "()")
			}

			i = 0
			cs := []string{}
			zs := []string{}
			vs := []string{}
			for p := range p.Props() {
				i++
				v := fmt.Sprintf("v%d", i)
				if c := w.present(p, v, alone); c != "true" {
					cs = append(cs, c)
				} else {
					zs = append(zs, w.nonzero(p, v))
				}

				switch p.(type) {
				case (graph.Field):
				case (graph.Edge):
					v = v + ".Ref()"
				default:
					panic("unknown type of index prop")
				}
				vs = append(vs, v)
			}
			// No part says whether the index is set, so it is set when any
			// part is not its zero; see [fileWork.present].
			if len(cs) == 0 {
				cs = append(cs, strings.Join(zs, " || "))
			}
			w.P("		if ", strings.Join(cs, " && "), " {")
			w.P("			return ", name_x+"By"+name_p, "(", strings.Join(vs, ", "), ")")
			w.P("		}")
			w.P("	}")

		default:
			panic("unknown type of graph element")
		}
	}
	w.P("")
	w.P("	return nil")
	w.P("}")
	w.P("")
}

// present is the condition under which `v`, the value the entity holds for
// `p`, names a row in a reference: that it is not the zero of its kind, which
// is what an unset field answers. `alone` is whether `p` is the whole key: a
// unique field, or an index of that one field. "true" is no condition.
//
// Not for a bool, whose zero is a value: a reference by an index holding one
// is as often to a false as to a true. Where the field has presence, it is
// asked whether it was set; where it has none, a false is what the row holds
// and there is nothing to ask. It was the empty string, which made a
// condition that does not parse (#3).
//
// Nor for an integer or a float in an index of more than one field, for the
// same reason: a unit with ordinal 0 is a row the index finds, and was not
// named by it (#8). It is asked as a bool is, by its `Has` where it has
// presence, and not at all where it has none. An integer or a float that is
// the whole key keeps `!= 0`: with no other part to say the key is meant, a
// zero there has to keep meaning "not said", or every row would be named by
// that key. So with a bool without presence that is the whole key: it is a
// key only when it is true, `v`, and never "true" outright, which named a row
// by it from an empty message. With presence, its `Has` decides, as anywhere.
// An enum keeps `!= 0` everywhere: its zero is the unspecified value, by the
// schema's own convention.
//
// An index is set only when one of its parts says so, and the parts without
// a condition say nothing: where it has a part with one, a string, an edge
// or a field with presence, that part decides. Where it has none, the index
// is set when any part is not its zero (see [fileWork.nonzero]), so an empty
// message names nothing by it. The row that holds the zero in every part is
// then not named by the index either, and only presence on one of its fields
// can mend that. It was `if true`, which named a row at its zeros from a
// message that said nothing.
func (w *fileWork) present(p graph.Prop, v string, alone bool) string {
	switch p.Type().Decay() {
	case ormpb.Type_TYPE_MESSAGE:
		return v + " != nil"
	case ormpb.Type_TYPE_BYTES, ormpb.Type_TYPE_STRING:
		return "len(" + v + ") > 0"
	case ormpb.Type_TYPE_INT, ormpb.Type_TYPE_UINT, ormpb.Type_TYPE_FLOAT:
		if alone || p.Type() == ormpb.Type_TYPE_ENUM {
			return v + " != 0"
		}
		return w.has(p)
	case ormpb.Type_TYPE_BOOL:
		if c := w.has(p); c != "true" || !alone {
			return c
		}
		return v
	}

	w.fail(fmt.Errorf("%s holds %s, of a kind a reference cannot be written for", p.FullName(), p.Type()))
	return "false"
}

// has is the condition under which a field whose zero is a value is set: its
// `Has` where it has presence, and "true", none, where it has none; see
// [fileWork.present].
func (w *fileWork) has(p graph.Prop) string {
	if p.Descriptor().HasPresence() {
		return "x." + w.accessor(w.entity.FullName(), p.Name(), "Has") + "()"
	}
	return "true"
}

// nonzero is whether `v`, a part of an index for which [fileWork.present]
// asks nothing, is not its zero: an integer, a float or a bool without
// presence.
func (w *fileWork) nonzero(p graph.Prop, v string) string {
	if p.Type().Decay() == ormpb.Type_TYPE_BOOL {
		return v
	}
	return v + " != 0"
}

func (w *fileWork) xRcvPick() {
	name_x := w.entity.Name()
	x_get := name_x + "GetRequest"

	w.P("func (x ", "*"+name_x, ") Pick() ", "*"+x_get, "{")
	w.P("	return x.Ref().Pick()")
	w.P("}")
	w.P("")
}

func (w *fileWork) xRcvPicks() {
	name_x := w.entity.Name()
	x_ref := name_x + "Ref"

	m_ref := w.msg("Ref")
	m_x := w.entity.FullName()

	w.P("func (x ", "*"+x_ref, ") Picks(v ", "*"+name_x, ") bool {")
	w.P("	switch x.", w.which(m_ref, "key"), "() {")
	for p := range w.entity.Keys() {
		w.P("	case ", w.caseOf(m_ref, p.Name()), ":")
		switch p := p.(type) {
		case (graph.Field):
			a := "x." + w.get(m_ref, p.Name()) + "()"
			b := "v." + w.get(m_x, p.Name()) + "()"
			switch p.Type().Decay() {
			case ormpb.Type_TYPE_BYTES:
				w.P("		return ", protogen.GoImportPath("bytes").Ident("Equal"), "(", a, ", ", b, ")")
			case ormpb.Type_TYPE_MESSAGE:
				w.P("		return ", protoEqual, "(", a, ", ", b, ")")
			default:
				w.P("		return ", a, " == ", b)
			}

		case (graph.Edge):
			panic("pick for edge not implemented")

		case (graph.Index):
			// The reference holds the index's own message, whose fields are
			// named as the entity's are but are not the entity's: either may
			// be the one whose accessors are mangled.
			m_by := w.msg("RefBy" + strs.GoCamelCase(p.Name()))
			w.P("		x := x." + w.get(m_ref, p.Name()) + "()")
			w.Pf("		return ")

			ps := slices.Collect(p.Props())
			for i, p := range ps {
				a := w.get(m_by, p.Name()) + "()"
				b := w.get(m_x, p.Name()) + "()"
				switch p := p.(type) {
				case (graph.Field):
					// The same split the single-field case above makes. A
					// `bytes` column is a slice, and `==` on two of those does
					// not compile -- which is only reachable once an index
					// holds one, so it went unnoticed while every index was
					// strings.
					if p.Type().Decay() == ormpb.Type_TYPE_BYTES {
						w.Pf("(%s(x.%s, v.%s))",
							w.QualifiedGoIdent(protogen.GoImportPath("bytes").Ident("Equal")), a, b)
						break
					}

					// And a message is a pointer, so `==` compiles and asks
					// whether the two are one message rather than whether they
					// say the same thing. Two timestamps of the same instant
					// are two messages.
					if p.Type().Decay() == ormpb.Type_TYPE_MESSAGE {
						w.Pf("(%s(x.%s, v.%s))", w.QualifiedGoIdent(protoEqual), a, b)
						break
					}

					w.Pf("(x.%s == v.%s)", a, b)
				case (graph.Edge):
					w.Pf("(x.%s.Picks(v.%s))", a, b)
				default:
					panic("unknown type of graph prop")
				}
				if i+1 < len(ps) {
					w.P(" &&")
				} else {
					w.P("")
				}
			}

		default:
			panic("unknown type of graph element")
		}
	}
	w.P("	default:")
	w.P("		return false")
	w.P("	}")
	w.P("}")
	w.P("")
}
