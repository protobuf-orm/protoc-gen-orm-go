package app

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
)

// fnNames are the names a function this app writes gives its parameters and
// its locals; see [nameParams].
type fnNames struct {
	// The parameters, one for each name asked, in the order asked.
	params []string

	// A local the body declares, by the name the writer gives it, to the name
	// it is written by.
	locals map[string]string
}

// local is the name the local the writer calls `name` is written by.
func (n fnNames) local(name string) string {
	if v, ok := n.locals[name]; ok {
		return v
	}
	return name
}

// nameParams decides the names of the parameters of a function whose
// parameters are named after the schema -- a field or an edge of an index --
// and of the locals its body declares. `want` are the names the parameters
// are named after, in order; `body` writes the function's body, the
// statements between its braces, with the names it is given.
//
//  1. A parameter keeps its name wherever that name is free, so a function
//     that always compiled is written as it always was.
//  2. A parameter whose name is a Go keyword, or the blank identifier, is
//     given its name with `_` after it, again until it is none of those and
//     no other parameter's.
//  3. A local gives way to the parameters: where a parameter is named as a
//     local the body declares (`x`), the local is renamed the same way. A
//     parameter's name is what a caller reads; a local's is nobody's.
//  4. A parameter does not hide what the body names otherwise -- a function or
//     a type of the package, a predeclared identifier, a package it qualifies
//     by -- and is renamed as in 2 if it would.
//
// What the body declares and names is read off the body itself: it is written
// once with parameters no schema can name, parsed, and walked. Nothing is
// listed beside the writer, so a name the body starts to use is minded the day
// it is. The signature is not read: a parameter's scope is the body, so it
// may be named as a type the signature names.
func nameParams(want []string, body func(n fnNames) string) fnNames {
	// A Greek letter is a letter to Go and to no proto identifier, which is
	// ASCII; so nothing the schema names is one of these.
	probe := fnNames{params: make([]string, len(want))}
	for i := range want {
		probe.params[i] = fmt.Sprintf("π%d", i)
	}
	declared, named := bodyNames(body(probe))
	for _, p := range probe.params {
		delete(named, p)
	}

	taken := func(name string) bool {
		return name == "_" || token.IsKeyword(name) || named[name]
	}

	n := fnNames{params: make([]string, len(want)), locals: map[string]string{}}
	used := map[string]bool{}
	for i, name := range want {
		if !taken(name) {
			n.params[i] = name
			used[name] = true
		}
	}
	for i, name := range want {
		if n.params[i] != "" {
			continue
		}
		for taken(name) || used[name] {
			name += "_"
		}
		n.params[i] = name
		used[name] = true
	}

	// The locals that meet no parameter keep their names, and those that do
	// take another free of the parameters, of what the body names and of the
	// other locals.
	locals := make([]string, 0, len(declared))
	for name := range declared {
		locals = append(locals, name)
	}
	sort.Strings(locals)
	kept := map[string]bool{}
	for _, name := range locals {
		if !used[name] {
			kept[name] = true
		}
	}
	for _, name := range locals {
		if kept[name] {
			continue
		}
		v := name
		for used[v] || named[v] || kept[v] || token.IsKeyword(v) {
			v += "_"
		}
		n.locals[name] = v
		kept[v] = true
	}

	return n
}

// bodyNames reads the function body `src`, the statements between its
// braces, and answers what it declares -- the locals -- and every other name
// it uses, whatever that refers to. A selector's name and a field's name in a
// composite literal are not among them: they are not in scope, and a
// parameter cannot hide them.
//
// A body that does not parse is this app's own mistake, whatever the schema
// is: the schema's names are in it only as the selectors and fields above, as
// the start of a longer name (`<Entity>RefBy<Index>`), which no keyword is,
// and as the parameters, which are not the schema's here.
func bodyNames(src string) (declared map[string]bool, named map[string]bool) {
	f, err := parser.ParseFile(token.NewFileSet(), "", "package p\n\nfunc _() {\n"+src+"\n}\n", 0)
	if err != nil {
		panic(fmt.Errorf("the body written to name its parameters does not parse: %w\n%s", err, src))
	}
	fn := f.Decls[0].(*ast.FuncDecl)

	declared = map[string]bool{}
	named = map[string]bool{}
	define := func(xs ...ast.Expr) {
		for _, x := range xs {
			if x, ok := x.(*ast.Ident); ok && x.Name != "_" {
				declared[x.Name] = true
			}
		}
	}
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.SelectorExpr:
			ast.Inspect(n.X, visit)
			return false
		case *ast.CompositeLit:
			if n.Type != nil {
				ast.Inspect(n.Type, visit)
			}
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if _, ok := kv.Key.(*ast.Ident); !ok {
						ast.Inspect(kv.Key, visit)
					}
					ast.Inspect(kv.Value, visit)
					continue
				}
				ast.Inspect(e, visit)
			}
			return false
		case *ast.AssignStmt:
			if n.Tok == token.DEFINE {
				define(n.Lhs...)
			}
		case *ast.RangeStmt:
			if n.Tok == token.DEFINE {
				define(n.Key, n.Value)
			}
		case *ast.ValueSpec:
			for _, x := range n.Names {
				define(x)
			}
		// A label is in a scope of its own.
		case *ast.BranchStmt:
			return false
		case *ast.LabeledStmt:
			ast.Inspect(n.Stmt, visit)
			return false
		case *ast.Ident:
			if n.Name != "_" && !declared[n.Name] {
				named[n.Name] = true
			}
		}
		return true
	}
	ast.Inspect(fn.Body, visit)

	// A name the body declares is the local's wherever it is used after.
	for name := range declared {
		delete(named, name)
	}
	return declared, named
}
