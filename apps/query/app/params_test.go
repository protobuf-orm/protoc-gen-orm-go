package app

import (
	"maps"
	"slices"
	"testing"
)

// What a body names is read off it, whatever it is: the locals it declares,
// and every other name, a function or a type of the package, a predeclared
// identifier or a package it qualifies by. A selector's name, a field's in a
// composite literal and a label are not in scope, and are not among them.
func TestTheBodysNamesAreReadOffIt(t *testing.T) {
	declared, named := bodyNames(`
	x := &LotRefByUnit{}
	if v, ok := m[k]; ok && v != nil {
		x.SetProduct(len(product))
	}
	for i, s := range ss {
		_ = i + len(s)
	}
	var zero T
outer:
	for {
		break outer
	}
	return LotRef_builder{Unit: x, Pick: bytes.Equal(a, b), K: zero}.Build()`)

	if got, want := slices.Sorted(maps.Keys(declared)), []string{"i", "ok", "s", "v", "x", "zero"}; !slices.Equal(got, want) {
		t.Errorf("declared %v, want %v", got, want)
	}
	if got, want := slices.Sorted(maps.Keys(named)), []string{"LotRefByUnit", "LotRef_builder", "T", "a", "b", "bytes", "k", "len", "m", "nil", "product", "ss"}; !slices.Equal(got, want) {
		t.Errorf("named %v, want %v", got, want)
	}
}

// The names are decided by the rules [nameParams] gives, for a body that
// declares `x` and names `len`, `nil`, `bytes` and the builder.
func TestTheParametersNames(t *testing.T) {
	body := func(n fnNames) string {
		return "\t" + n.local("x") + " := &LotRefByUnit{}\n" +
			"\t_ = len(" + n.params[0] + ") == 0 && nil == nil\n" +
			"\treturn LotRef_builder{Unit: " + n.local("x") + ", Pick: bytes.Equal}.Build()"
	}
	for _, c := range []struct {
		want   []string
		params []string
		x      string
	}{
		{[]string{"product", "ordinal"}, []string{"product", "ordinal"}, "x"},
		{[]string{"x", "type"}, []string{"x", "type_"}, "x_"},
		{[]string{"type", "type_", "x_", "x"}, []string{"type__", "type_", "x_", "x"}, "x__"},
		{[]string{"len", "nil", "bytes", "LotRef_builder", "Unit", "Pick"}, []string{"len_", "nil_", "bytes_", "LotRef_builder_", "Unit", "Pick"}, "x"},
		{[]string{"_", "string", "LotByUnit"}, []string{"__", "string", "LotByUnit"}, "x"},
	} {
		n := nameParams(c.want, body)
		if !slices.Equal(n.params, c.params) || n.local("x") != c.x {
			t.Errorf("%v: %v and the local %s, want %v and %s", c.want, n.params, n.local("x"), c.params, c.x)
		}
	}
}
