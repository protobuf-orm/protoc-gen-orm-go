package app

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strings"
	"sync"

	"github.com/protobuf-orm/protobuf-orm/graph"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/pluginpb"
)

// Member is a name the generated store has whatever the entities are: a field
// or a method of a generated type with a method named after each entity, or a
// declaration of the package the store is written in.
type Member struct {
	Name string
	Of   string // the generated type, "Overlay", ...; "" for the package
	Kind string // "field" or "method"; "type", "function", "variable" or "constant"
}

// Form is a name the generated store gives each entity: `Prefix` + the
// entity's name + `Suffix`, as a `Kind` of `Of` ("" for the package).
type Form struct {
	Of     string
	Kind   string
	Prefix string
	Suffix string
}

// Name is the form's name for the entity named `name`.
func (f Form) Name(name string) string { return f.Prefix + name + f.Suffix }

// Members are what the generated types with a method named after each entity
// declare for themselves, or have from what they embed.
//
// The generated Server has a method named after each entity, `Server.Lot()`,
// and so has everything that implements it or embeds it, so an entity named
// after one of these is a method beside a field or a second method of the
// same name, and the package does not compile -- an entity named Next made a
// Server whose Next is not the one Middleware means, and the error said
// nothing of the name. The members are the generated code's public surface,
// and none is renamed for it: such an entity is refused instead ([Refuse]).
//
// They are read from what this app writes rather than listed by hand. The
// store is written twice: once for a single entity, whose name nothing else
// in the store has, to find the types that get a method per entity -- those
// that declare one named after it, or embed a type that does -- and once for
// no entity at all, to take those types' fields and methods from the Go it
// came out as. A member added to the store is refused the day it is added,
// and so is one of a type that starts to have a method per entity, without a
// list somewhere having to be told.
func Members() []Member { return readOnce().members }

// PackageNames are what the generated store declares in its package whatever
// the entities are: every type, function, variable and constant, exported or
// not. An entity's message is a type of the same package, so an entity named
// as one of them is a second declaration of the name and does not compile
// (`Client redeclared in this block`). Read off the store written for no
// entity, as [Members] are.
func PackageNames() []Member { return readOnce().pkg }

// Forms are the names the generated store gives each entity, in its package
// and in the types with a method per entity: read off the store written for
// the single entity of [Members], as the names it has that contain the
// entity's. The message protoc-gen-go writes for the entity is one more, a
// type of the package named as the entity is.
//
// Two entities of one store meet when a form of one is a form of the other in
// the same place -- `Box` and `BoxServer` give UnimplementedServer the field
// BoxServer of the one and the method BoxServer of the other -- and such a
// pair is refused ([Refuse]).
func Forms() []Form { return readOnce().forms }

type store struct {
	members []Member
	pkg     []Member
	forms   []Form
}

var (
	storeOnce sync.Once
	theStore  store
)

func readOnce() store {
	storeOnce.Do(func() { theStore = readStore() })
	return theStore
}

// probe is an entity of the name alone, which is all the store reads of one.
type probe struct {
	graph.Entity
	name string
}

func (p probe) Name() string { return p.name }

// probeName is a name no name of the generated store contains; readStore
// fails rather than answer wrongly if one ever does.
const probeName = "OrmGoMembersProbe"

func readStore() store {
	withProbe := writeFor([]graph.Entity{probe{name: probeName}})
	none := writeFor(nil)

	s := store{pkg: none.pkg}
	for _, m := range none.pkg {
		if strings.Contains(m.Name, probeName) {
			panic(fmt.Errorf("members of the store: %s names the probe; choose another", m.Name))
		}
	}

	// The entity's message, which protoc-gen-go writes beside the store.
	s.forms = append(s.forms, Form{Of: "", Kind: "type"})
	for _, m := range withProbe.pkg {
		if pre, suf, ok := strings.Cut(m.Name, probeName); ok {
			s.forms = append(s.forms, Form{Of: "", Kind: m.Kind, Prefix: pre, Suffix: suf})
		}
	}

	for _, t := range none.order {
		if !withProbe.hasMethod(t, probeName, map[string]bool{}) {
			continue
		}

		seen := map[string]bool{}
		for _, m := range none.members(t, map[string]bool{}) {
			if strings.Contains(m.Name, probeName) {
				panic(fmt.Errorf("members of the store: %s of %s names the probe; choose another", m.Name, t))
			}
			if seen[m.Name] {
				// The type's own shadows what it embeds, and it comes first.
				continue
			}
			seen[m.Name] = true
			s.members = append(s.members, Member{m.Name, t, m.Kind})
		}

		seen = map[string]bool{}
		for _, m := range withProbe.members(t, map[string]bool{}) {
			pre, suf, ok := strings.Cut(m.Name, probeName)
			if !ok || seen[m.Name] {
				continue
			}
			seen[m.Name] = true
			s.forms = append(s.forms, Form{Of: t, Kind: m.Kind, Prefix: pre, Suffix: suf})
		}
	}
	if len(s.members) == 0 || len(s.pkg) == 0 {
		panic(errors.New("members of the store: the store written for no entity has no member of a type with a method per entity, or declares nothing"))
	}

	return s
}

// decls are the declarations of a generated store.
type decls struct {
	order   []string // type names, as declared
	types   map[string]ast.Expr
	methods map[string][]string // receiver type -> method names, as declared
	pkg     []Member            // every package-level name, as declared
}

// writeFor writes the store as [App.Run] does for the entities `vs`, and
// reads its declarations.
func writeFor(vs []graph.Entity) decls {
	const pkg = protogen.GoImportPath("example.com/members")

	p, err := protogen.Options{}.New(&pluginpb.CodeGeneratorRequest{})
	if err != nil {
		panic(fmt.Errorf("members of the store: %w", err))
	}
	gf := p.NewGeneratedFile("members/store.g.go", pkg)
	gf.P("package members")
	gf.P()
	w := &Work{GeneratedFile: gf, Entities: vs, Package: pkg}
	w.write()

	src, err := gf.Content()
	if err != nil {
		panic(fmt.Errorf("members of the store: %w", err))
	}
	f, err := parser.ParseFile(token.NewFileSet(), "store.g.go", src, 0)
	if err != nil {
		panic(fmt.Errorf("members of the store: %w", err))
	}

	d := decls{types: map[string]ast.Expr{}, methods: map[string][]string{}}
	for _, decl := range f.Decls {
		switch decl := decl.(type) {
		case *ast.GenDecl:
			for _, s := range decl.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					d.order = append(d.order, s.Name.Name)
					d.types[s.Name.Name] = s.Type
					d.pkg = append(d.pkg, Member{Name: s.Name.Name, Kind: "type"})
				case *ast.ValueSpec:
					kind := "variable"
					if decl.Tok == token.CONST {
						kind = "constant"
					}
					for _, n := range s.Names {
						if n.Name != "_" {
							d.pkg = append(d.pkg, Member{Name: n.Name, Kind: kind})
						}
					}
				}
			}
		case *ast.FuncDecl:
			if decl.Recv == nil {
				d.pkg = append(d.pkg, Member{Name: decl.Name.Name, Kind: "function"})
				continue
			}
			if len(decl.Recv.List) != 1 {
				continue
			}
			if recv := typeName(decl.Recv.List[0].Type); recv != "" {
				d.methods[recv] = append(d.methods[recv], decl.Name.Name)
			}
		}
	}

	return d
}

// typeName is the name of the type `x` spells, without a pointer or a
// package, or "" if it is not a named type.
func typeName(x ast.Expr) string {
	switch x := x.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.StarExpr:
		return typeName(x.X)
	case *ast.SelectorExpr:
		return x.Sel.Name
	}
	return ""
}

// fieldsOf are the fields of the struct `t`, or of the interface `t` its
// methods and what it embeds; nil if `t` is neither.
func (d decls) fieldsOf(t string) []*ast.Field {
	switch x := d.types[t].(type) {
	case *ast.StructType:
		return x.Fields.List
	case *ast.InterfaceType:
		return x.Methods.List
	}
	return nil
}

// hasMethod reports whether `t` has a method named `name`: declares it, or
// embeds a type of this store that has.
func (d decls) hasMethod(t, name string, visiting map[string]bool) bool {
	if visiting[t] {
		return false
	}
	visiting[t] = true

	for _, m := range d.methods[t] {
		if m == name {
			return true
		}
	}
	_, isInterface := d.types[t].(*ast.InterfaceType)
	for _, f := range d.fieldsOf(t) {
		if len(f.Names) == 0 {
			if d.hasMethod(typeName(f.Type), name, visiting) {
				return true
			}
			continue
		}
		if isInterface {
			for _, n := range f.Names {
				if n.Name == name {
					return true
				}
			}
		}
	}
	return false
}

// members are the fields and methods of `t`: its own first, in the order of
// their names, then each of what it embeds; names may repeat.
func (d decls) members(t string, visiting map[string]bool) []Member {
	if visiting[t] {
		return nil
	}
	visiting[t] = true

	_, isInterface := d.types[t].(*ast.InterfaceType)
	own := []Member{}
	embedded := []string{}
	for _, f := range d.fieldsOf(t) {
		if len(f.Names) == 0 {
			name := typeName(f.Type)
			if name == "" {
				continue
			}
			embedded = append(embedded, name)
			if !isInterface {
				// An embedded field is named after its type.
				own = append(own, Member{Name: name, Of: t, Kind: "field"})
			}
			continue
		}
		kind := "field"
		if isInterface {
			kind = "method"
		}
		for _, n := range f.Names {
			own = append(own, Member{Name: n.Name, Of: t, Kind: kind})
		}
	}
	for _, m := range d.methods[t] {
		own = append(own, Member{Name: m, Of: t, Kind: "method"})
	}
	sort.SliceStable(own, func(i, j int) bool { return own[i].Name < own[j].Name })

	vs := own
	for _, e := range embedded {
		vs = append(vs, d.members(e, visiting)...)
	}
	return vs
}

// Refuse answers every reason an entity of the files this run generates
// cannot be called what it is, or nil:
//
//   - it is named as a declaration of the store's package ([PackageNames]);
//   - a name the store gives it is already a member of a generated type with
//     a method named after each entity ([Members], [Forms]);
//   - a name the store gives it is a name the store gives another entity in
//     the same place ([Forms]), and both are named.
//
// Entities of two Go packages are in two stores (see [App.Run]), where no
// name of one meets a name of the other.
func Refuse(p *protogen.Plugin, g *graph.Graph) error {
	errs := []error{}
	for _, v := range packagesOf(p, g) {
		errs = append(errs, refuse(v.entities)...)
	}
	return errors.Join(errs...)
}

// refuse answers the reasons of [Refuse] for the entities `vs` of one store.
func refuse(vs []graph.Entity) []error {
	s := readOnce()
	fixed := map[string]map[string]Member{"": {}} // place -> name -> member
	for _, m := range s.pkg {
		fixed[""][m.Name] = m
	}
	for _, m := range s.members {
		if fixed[m.Of] == nil {
			fixed[m.Of] = map[string]Member{}
		}
		fixed[m.Of][m.Name] = m
	}

	errs := []error{}
	for _, e := range vs {
		for _, f := range s.forms {
			m, ok := fixed[f.Of][f.Name(e.Name())]
			if !ok {
				continue
			}
			switch {
			case f.Of == "":
				errs = append(errs, fmt.Errorf(
					"%s: the generated store declares %s in this package already; name the entity otherwise",
					e.FullName(), m.Name))
			case f.Prefix == "" && f.Suffix == "" && f.Kind == "method":
				errs = append(errs, fmt.Errorf(
					"%s: the generated %s has a method named after each entity, and %s is already a %s of the generated %s; name the entity otherwise",
					e.FullName(), f.Of, m.Name, m.Kind, f.Of))
			default:
				errs = append(errs, fmt.Errorf(
					"%s: the generated %s has a %s %s for each entity, and %s is already a %s of the generated %s; name the entity otherwise",
					e.FullName(), f.Of, f.Kind, f.Name("<entity>"), m.Name, m.Kind, f.Of))
			}
		}
	}

	// Each pair once, in the order the entities are declared.
	for i, a := range vs {
		for _, b := range vs[i+1:] {
			for _, fa := range s.forms {
				for _, fb := range s.forms {
					// The same form of two names is the same name only if the
					// names are, and two entities of one name are not this
					// generator's to refuse.
					if fa == fb || fa.Of != fb.Of || fa.Name(a.Name()) != fb.Name(b.Name()) {
						continue
					}
					place := "store's package"
					if fa.Of != "" {
						place = fa.Of
					}
					errs = append(errs, fmt.Errorf(
						"%s and %s: the generated %s has the %s %s for %s and the %s %s for %s; name one of them otherwise",
						a.FullName(), b.FullName(), place,
						fa.Kind, fa.Name(a.Name()), a.FullName(),
						fb.Kind, fb.Name(b.Name()), b.FullName()))
				}
			}
		}
	}

	return errs
}
