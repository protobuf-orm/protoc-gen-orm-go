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
			c := ""
			switch p.Type().Decay() {
			case ormpb.Type_TYPE_MESSAGE:
				c = "v != nil"
			case ormpb.Type_TYPE_BYTES, ormpb.Type_TYPE_STRING:
				c = "len(v) > 0"
			case ormpb.Type_TYPE_FLOAT, ormpb.Type_TYPE_INT, ormpb.Type_TYPE_UINT:
				c = "v != 0"
			}
			w.P("	if v := ", u, "; ", c, " {")
			w.P("		return ", w.xFnRefByField(p), "(v)")
			w.P("	}")

		case (graph.Edge):
			panic("pick for edge not implemented")

		case (graph.Index):
			w.P("	{")
			i := 0
			for p := range p.Props() {
				i++
				v := fmt.Sprintf("v%d", i)
				w.P("		", v, " := ", "x."+w.get(w.entity.FullName(), p.Name()), "()")
			}

			i = 0
			cs := []string{}
			vs := []string{}
			for p := range p.Props() {
				i++
				c := ""
				v := fmt.Sprintf("v%d", i)

				switch p.Type().Decay() {
				case ormpb.Type_TYPE_MESSAGE:
					c = fmt.Sprintf("%s != nil", v)
				case ormpb.Type_TYPE_BYTES, ormpb.Type_TYPE_STRING:
					c = fmt.Sprintf("len(%s) > 0", v)
				case ormpb.Type_TYPE_FLOAT, ormpb.Type_TYPE_INT, ormpb.Type_TYPE_UINT:
					c = fmt.Sprintf("%s != 0", v)
				}

				switch p.(type) {
				case (graph.Field):
				case (graph.Edge):
					v = v + ".Ref()"
				default:
					panic("unknown type of index prop")
				}
				cs = append(cs, c)
				vs = append(vs, v)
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
