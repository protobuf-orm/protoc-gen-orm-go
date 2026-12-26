package main

import (
	"fmt"
	"go/token"
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/protobuf-orm/protobuf-orm/ormpb"
	storeapp "github.com/protobuf-orm/protoc-gen-orm-go/apps/store/app"
	"github.com/protobuf-orm/protoc-gen-orm-go/internal/apptest"
	"github.com/protobuf-orm/protoc-gen-orm-go/internal/names"
)

// The plugin assumes the opaque API, and is told otherwise by the options
// protoc-gen-go takes. The file is proto3, whose default is the open API, so
// what it answers with nothing said is the plugin's own assumption.
func TestTheOpaqueAPIIsAssumedUnlessToldOtherwise(t *testing.T) {
	str := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name:     proto.String(name),
			Number:   proto.Int32(number),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			JsonName: proto.String(name),
		}
	}
	file := &descriptorpb.FileDescriptorProto{
		Name:    proto.String("apptest/artifact.proto"),
		Package: proto.String("apptest"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{GoPackage: proto.String("example.com/apptest")},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name:  proto.String("Artifact"),
			Field: []*descriptorpb.FieldDescriptorProto{str("label", 3), str("get_label", 4)},
		}},
	}

	for _, c := range []struct {
		param string
		want  string // the setter of `label`; empty for none
	}{
		{"", "SetLabel"},
		{"store.name=store.g.go", "SetLabel"},
		{"default_api_level=API_HYBRID", "Set_Label"},
		{"apilevelMapptest/artifact.proto=API_HYBRID", "Set_Label"},
		{"default_api_level=API_OPEN", ""},
	} {
		t.Run(c.param, func(t *testing.T) {
			p, err := options(&Handler{}).New(&pluginpb.CodeGeneratorRequest{
				FileToGenerate: []string{"apptest/artifact.proto"},
				Parameter:      proto.String(c.param),
				ProtoFile:      []*descriptorpb.FileDescriptorProto{file},
			})
			if err != nil {
				t.Fatalf("protogen: %s", err)
			}

			f, err := names.New(p.Files).Field("apptest.Artifact", "label")
			if err != nil || f == nil {
				t.Fatalf("label: %v, %v", f, err)
			}
			got, err := names.Method(f, "Set")
			if c.want == "" {
				if err == nil {
					t.Errorf("the open API has a setter %s", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("setter: %s", err)
			}
			if got != c.want {
				t.Errorf("setter of label = %s, want %s", got, c.want)
			}
		})
	}
}

// request is a request to generate Artifact's schema and its contract, with
// every file they import, as buf makes it; `edit` may change the contract.
func request(edit func(svc *descriptorpb.FileDescriptorProto)) *pluginpb.CodeGeneratorRequest {
	seen := map[string]bool{}
	files := []*descriptorpb.FileDescriptorProto{}
	var add func(fd protoreflect.FileDescriptor)
	add = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		for i := range fd.Imports().Len() {
			add(fd.Imports().Get(i).FileDescriptor)
		}
		files = append(files, protodesc.ToFileDescriptorProto(fd))
	}
	add(apptest.File_apptest_artifact_svc_g_proto)

	for _, f := range files {
		if f.GetName() == "apptest/artifact_svc.g.proto" {
			edit(f)
		}
	}

	return &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"apptest/artifact.proto", "apptest/artifact_svc.g.proto"},
		Parameter:      proto.String("module=github.com/protobuf-orm/protoc-gen-orm-go,query.namer=query.g.go"),
		ProtoFile:      files,
	}
}

// run is what the plugin answers `req` with: the query helpers it wrote, or
// the error it failed with.
func run(t *testing.T, req *pluginpb.CodeGeneratorRequest) (string, error) {
	t.Helper()
	h := Handler{}
	p, err := options(&h).New(req)
	if err != nil {
		t.Fatalf("protogen: %s", err)
	}
	if err := h.Run(p); err != nil {
		return "", err
	}
	for _, f := range p.Response().GetFile() {
		if strings.HasSuffix(f.GetName(), "query.g.go") {
			return f.GetContent(), nil
		}
	}
	t.Fatal("no query helpers were written")
	return "", nil
}

func TestTheNamesAreTheContractsOnes(t *testing.T) {
	got, err := run(t, request(func(*descriptorpb.FileDescriptorProto) {}))
	if err != nil {
		t.Fatalf("run: %s", err)
	}
	for _, want := range []string{"x.SetBuild_(build)", "ArtifactRef_builder{Build_: x}", "x.GetGetLabel()"} {
		if !strings.Contains(got, want) {
			t.Errorf("the helpers do not say %s", want)
		}
	}
}

// The contracts are written by protoc-gen-orm-service in the same run as this,
// so the one this reads is the run before's. After a key is added, it has no
// field for it yet: the run writes what it always wrote for it, and does not
// fail, since a failed run would write no contract and the next would fail
// again.
func TestAContractWithoutTheFieldYet(t *testing.T) {
	req := request(func(svc *descriptorpb.FileDescriptorProto) {
		for _, m := range svc.GetMessageType() {
			if m.GetName() != "ArtifactRef" {
				continue
			}
			fs := m.GetField()[:0]
			for _, f := range m.GetField() {
				if f.GetName() != "build" {
					fs = append(fs, f)
				}
			}
			m.Field = fs
		}
	})

	got, err := run(t, req)
	if err != nil {
		t.Fatalf("the run failed on a contract of the run before: %s", err)
	}
	// What is in the contract is asked; what is not yet is as it was.
	if !strings.Contains(got, "x.SetBuild_(build)") {
		t.Error("the index's own message, which is there, was not asked")
	}
	if !strings.Contains(got, "ArtifactRef_builder{Build: x}") {
		t.Error("the field that is not in the reference yet is not written as before")
	}
}

// A unique edge is a key of the entity, and this generator does not write an
// edge as a way to name a row, as protoc-gen-orm-service does not: it is
// refused by name where a reference is written. It was a panic. An entity
// asked nothing that names a row has no reference, and is not refused.
func TestAUniqueEdgeIsRefusedByName(t *testing.T) {
	str := func(name string, number int32, opts *ormpb.FieldOptions) *descriptorpb.FieldDescriptorProto {
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, ormpb.E_Field, opts)
		return &descriptorpb.FieldDescriptorProto{
			Name:     proto.String(name),
			Number:   proto.Int32(number),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			JsonName: proto.String(name),
			Options:  o,
		}
	}
	id := func() *descriptorpb.FieldDescriptorProto {
		return str("id", 1, ormpb.FieldOptions_builder{Key: proto.Bool(true)}.Build())
	}
	entity := func(name string, rpc *ormpb.RpcOptions, fields ...*descriptorpb.FieldDescriptorProto) *descriptorpb.DescriptorProto {
		o := &descriptorpb.MessageOptions{}
		proto.SetExtension(o, ormpb.E_Message, ormpb.MessageOptions_builder{Rpc: rpc}.Build())
		return &descriptorpb.DescriptorProto{Name: proto.String(name), Field: fields, Options: o}
	}
	request := func(rpc *ormpb.RpcOptions) *pluginpb.CodeGeneratorRequest {
		o := &descriptorpb.FieldOptions{}
		proto.SetExtension(o, ormpb.E_Edge, ormpb.EdgeOptions_builder{Unique: proto.Bool(true)}.Build())
		site := &descriptorpb.FieldDescriptorProto{
			Name:     proto.String("site"),
			Number:   proto.Int32(2),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
			TypeName: proto.String(".t.Site"),
			JsonName: proto.String("site"),
			Options:  o,
		}
		file := &descriptorpb.FileDescriptorProto{
			Name:       proto.String("t/lot.proto"),
			Package:    proto.String("t"),
			Dependency: []string{"orm.proto"},
			Syntax:     proto.String("editions"),
			Edition:    descriptorpb.Edition_EDITION_2023.Enum(),
			Options:    &descriptorpb.FileOptions{GoPackage: proto.String("example.com/t")},
			MessageType: []*descriptorpb.DescriptorProto{
				entity("Lot", rpc, id(), site),
				entity("Site", ormpb.RpcOptions_builder{Add: &ormpb.RpcAdd{}}.Build(), id()),
			},
		}

		files := []*descriptorpb.FileDescriptorProto{}
		seen := map[string]bool{}
		var add func(fd protoreflect.FileDescriptor)
		add = func(fd protoreflect.FileDescriptor) {
			if seen[fd.Path()] {
				return
			}
			seen[fd.Path()] = true
			for i := range fd.Imports().Len() {
				add(fd.Imports().Get(i).FileDescriptor)
			}
			files = append(files, protodesc.ToFileDescriptorProto(fd))
		}
		add(ormpb.File_orm_proto)

		return &pluginpb.CodeGeneratorRequest{
			FileToGenerate: []string{"t/lot.proto"},
			Parameter:      proto.String("query.namer=query.g.go"),
			ProtoFile:      append(files, file),
		}
	}
	generate := func(t *testing.T, req *pluginpb.CodeGeneratorRequest) error {
		t.Helper()
		h := Handler{}
		p, err := options(&h).New(req)
		if err != nil {
			t.Fatalf("protogen: %s", err)
		}
		return h.Run(p)
	}

	t.Run("where a row is named", func(t *testing.T) {
		err := generate(t, request(ormpb.RpcOptions_builder{Get: &ormpb.RpcGet{}}.Build()))
		const want = "t.Lot.site: the edge is unique, and this generator does not write an edge as a way to name a row"
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want one that says %q", err, want)
		}
	})
	t.Run("where none is", func(t *testing.T) {
		if err := generate(t, request(ormpb.RpcOptions_builder{Add: &ormpb.RpcAdd{}}.Build())); err != nil {
			t.Errorf("an entity with no reference was refused: %s", err)
		}
	})
}

// generateStore runs the plugin for one file of package t declaring the
// entities `names`, each with a key and add and get, and answers the store it
// wrote, or the error it was refused with -- having written nothing.
func generateStore(t *testing.T, names ...string) (string, error) {
	t.Helper()
	file := &descriptorpb.FileDescriptorProto{
		Name:       proto.String("t/x.proto"),
		Package:    proto.String("t"),
		Dependency: []string{"orm.proto"},
		Syntax:     proto.String("editions"),
		Edition:    descriptorpb.Edition_EDITION_2023.Enum(),
		Options:    &descriptorpb.FileOptions{GoPackage: proto.String("example.com/t")},
	}
	for _, name := range names {
		key := &descriptorpb.FieldOptions{}
		proto.SetExtension(key, ormpb.E_Field, ormpb.FieldOptions_builder{Key: proto.Bool(true)}.Build())
		o := &descriptorpb.MessageOptions{}
		proto.SetExtension(o, ormpb.E_Message, ormpb.MessageOptions_builder{
			Rpc: ormpb.RpcOptions_builder{Add: &ormpb.RpcAdd{}, Get: &ormpb.RpcGet{}}.Build(),
		}.Build())
		file.MessageType = append(file.MessageType, &descriptorpb.DescriptorProto{
			Name: proto.String(name),
			Field: []*descriptorpb.FieldDescriptorProto{{
				Name:     proto.String("id"),
				Number:   proto.Int32(1),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
				JsonName: proto.String("id"),
				Options:  key,
			}},
			Options: o,
		})
	}

	files := []*descriptorpb.FileDescriptorProto{}
	seen := map[string]bool{}
	var add func(fd protoreflect.FileDescriptor)
	add = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		for i := range fd.Imports().Len() {
			add(fd.Imports().Get(i).FileDescriptor)
		}
		files = append(files, protodesc.ToFileDescriptorProto(fd))
	}
	add(ormpb.File_orm_proto)

	h := Handler{}
	p, err := options(&h).New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"t/x.proto"},
		Parameter:      proto.String("query.namer=query.g.go"),
		ProtoFile:      append(files, file),
	})
	if err != nil {
		t.Fatalf("protogen: %s", err)
	}
	if err := h.Run(p); err != nil {
		if n := len(p.Response().GetFile()); n != 0 {
			t.Errorf("refused, and wrote %d files", n)
		}
		return "", err
	}
	for _, f := range p.Response().GetFile() {
		if strings.HasSuffix(f.GetName(), "store.g.go") {
			return f.GetContent(), nil
		}
	}
	t.Fatal("no store was written")
	return "", nil
}

// An entity named after a field or a method of a generated type with a method
// named after each entity is refused before anything is written, saying
// which; every one of them is named at once; and an entity whose name only
// resembles one is written as before. It was a package that did not compile:
// an entity named Next made a Server whose Next is not the one Middleware
// means, and the error said nothing of the name.
func TestAnEntityNamedAfterAMemberOfTheStoreIsRefused(t *testing.T) {
	sentence := func(m storeapp.Member) string {
		return "t." + m.Name + ": the generated " + m.Of + " has a method named after each entity, and " +
			m.Name + " is already a " + m.Kind + " of the generated " + m.Of + "; name the entity otherwise"
	}

	ms := storeapp.Members()
	for _, want := range []storeapp.Member{
		{Name: "Next", Of: "Overlay", Kind: "method"},
		{Name: "Server", Of: "Overlay", Kind: "field"},
	} {
		if !slices.Contains(ms, want) {
			t.Errorf("%+v is not among the members of the generated store: %+v", want, ms)
		}
	}

	for _, m := range ms {
		t.Run(m.Of+"."+m.Name, func(t *testing.T) {
			// Server is a type of the package too, and refused as one as well.
			_, err := generateStore(t, "Lot", m.Name)
			if want := sentence(m); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got  %v\nwant it to say %q", err, want)
			}
			if err != nil && strings.Contains(err.Error(), "t.Lot") {
				t.Errorf("Lot was refused: %q", err)
			}
		})
	}
	t.Run("Next, and nothing else", func(t *testing.T) {
		_, err := generateStore(t, "Lot", "Next")
		if want := sentence(storeapp.Member{Name: "Next", Of: "Overlay", Kind: "method"}); err == nil || err.Error() != want {
			t.Errorf("got  %v\nwant %q", err, want)
		}
	})

	t.Run("two in one schema", func(t *testing.T) {
		_, err := generateStore(t, "Next", "Lot", "Server")
		if err == nil {
			t.Fatal("generated a store for Next and Server")
		}
		for _, want := range []string{
			sentence(storeapp.Member{Name: "Next", Of: "Overlay", Kind: "method"}),
			sentence(storeapp.Member{Name: "Server", Of: "Overlay", Kind: "field"}),
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("got  %q\nwant it to say %q", err, want)
			}
		}
		if strings.Contains(err.Error(), "t.Lot") {
			t.Errorf("Lot was refused: %q", err)
		}
	})

	t.Run("one that only resembles a member", func(t *testing.T) {
		got, err := generateStore(t, "Nexus", "Servers", "NextLot")
		if err != nil {
			t.Fatalf("refused: %s", err)
		}
		for _, want := range []string{
			"Nexus() NexusServiceServer",
			"Servers() ServersServiceServer",
			"NextLot() NextLotServiceServer",
			"func (s Overlay) Next() Server",
		} {
			if !strings.Contains(got, want) {
				t.Errorf("the store does not say %s", want)
			}
		}
	})
}

// An entity named as a declaration of the store's package is a second
// declaration of the name beside its message, and is refused by name: it was
// `Client redeclared in this block`. Every one of them at once; one that only
// resembles one is written as before.
func TestAnEntityNamedAsADeclarationOfTheStoresPackageIsRefused(t *testing.T) {
	sentence := func(name string) string {
		return "t." + name + ": the generated store declares " + name + " in this package already; name the entity otherwise"
	}

	ns := storeapp.PackageNames()
	for _, want := range []storeapp.Member{
		{Name: "Client", Kind: "type"},
		{Name: "client", Kind: "type"},
		{Name: "Builder", Kind: "type"},
		{Name: "Build", Kind: "function"},
		{Name: "Iter", Kind: "function"},
	} {
		if !slices.Contains(ns, want) {
			t.Errorf("%+v is not among the declarations of the store's package: %+v", want, ns)
		}
	}

	for _, n := range ns {
		t.Run(n.Name, func(t *testing.T) {
			_, err := generateStore(t, "Lot", n.Name)
			want := sentence(n.Name)
			if !token.IsExported(n.Name) {
				// `client`: the graph refuses it before this generator is
				// asked, since protoc-gen-go exports a message's name and an
				// entity is written by its own.
				want = "t." + n.Name + ": an entity is written into Go by its name"
			}
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("got  %v\nwant it to say %q", err, want)
			}
			if err != nil && strings.Contains(err.Error(), "t.Lot") {
				t.Errorf("Lot was refused: %q", err)
			}
		})
	}

	t.Run("two in one schema", func(t *testing.T) {
		_, err := generateStore(t, "Client", "Lot", "Builder")
		if err == nil {
			t.Fatal("generated a store for Client and Builder")
		}
		if got, want := err.Error(), sentence("Client")+"\n"+sentence("Builder"); got != want {
			t.Errorf("got  %q\nwant %q", got, want)
		}
	})

	t.Run("one that only resembles one", func(t *testing.T) {
		got, err := generateStore(t, "Clients", "Builds", "Iteration")
		if err != nil {
			t.Fatalf("refused: %s", err)
		}
		for _, want := range []string{"Clients() ClientsServiceClient", "Builds() BuildsServiceServer", "Iteration() IterationServiceServer"} {
			if !strings.Contains(got, want) {
				t.Errorf("the store does not say %s", want)
			}
		}
	})
}

// Two entities one of which the store names as the other's member meet in the
// type that has both, and are refused as a pair, both named: Box and BoxServer
// gave UnimplementedServer and StaticServer the field BoxServer of Box and the
// method BoxServer of BoxServer, `field and method with the same name
// BoxServer`. Either one alone is written.
func TestTwoEntitiesTheStoreGivesOneNameAreRefused(t *testing.T) {
	fs := storeapp.Forms()
	for _, want := range []storeapp.Form{
		{Of: "", Kind: "type"},
		{Of: "UnimplementedServer", Kind: "field", Suffix: "Server"},
		{Of: "StaticServer", Kind: "field", Suffix: "Server"},
		{Of: "client", Kind: "field", Prefix: "_"},
		{Of: "Server", Kind: "method"},
	} {
		if !slices.Contains(fs, want) {
			t.Errorf("%+v is not among the forms of the store: %+v", want, fs)
		}
	}

	pair := func(of string) string {
		return "t.Box and t.BoxServer: the generated " + of +
			" has the field BoxServer for t.Box and the method BoxServer for t.BoxServer; name one of them otherwise"
	}
	for _, names := range [][]string{{"Box", "Lot", "BoxServer"}, {"BoxServer", "Box"}} {
		t.Run(strings.Join(names, ","), func(t *testing.T) {
			_, err := generateStore(t, names...)
			if err == nil {
				t.Fatal("generated a store for Box and BoxServer")
			}
			want := []string{pair("UnimplementedServer"), pair("StaticServer")}
			if names[0] == "BoxServer" {
				want = []string{
					"t.BoxServer and t.Box: the generated UnimplementedServer has the method BoxServer for t.BoxServer and the field BoxServer for t.Box; name one of them otherwise",
					"t.BoxServer and t.Box: the generated StaticServer has the method BoxServer for t.BoxServer and the field BoxServer for t.Box; name one of them otherwise",
				}
			}
			if got := err.Error(); got != strings.Join(want, "\n") {
				t.Errorf("got  %q\nwant %q", got, strings.Join(want, "\n"))
			}
		})
	}

	for _, names := range [][]string{{"Box"}, {"BoxServer"}, {"Box", "BoxServers", "Boxes"}} {
		t.Run("alone "+strings.Join(names, ","), func(t *testing.T) {
			if _, err := generateStore(t, names...); err != nil {
				t.Errorf("refused: %s", err)
			}
		})
	}
}

// files are `fd` and every file it imports, in the order buf sends them.
func files(fd protoreflect.FileDescriptor) []*descriptorpb.FileDescriptorProto {
	seen := map[string]bool{}
	vs := []*descriptorpb.FileDescriptorProto{}
	var add func(fd protoreflect.FileDescriptor)
	add = func(fd protoreflect.FileDescriptor) {
		if seen[fd.Path()] {
			return
		}
		seen[fd.Path()] = true
		for i := range fd.Imports().Len() {
			add(fd.Imports().Get(i).FileDescriptor)
		}
		vs = append(vs, protodesc.ToFileDescriptorProto(fd))
	}
	add(fd)
	return vs
}

// Spool's reel is over `x`, `type`, `range` and the edge `default`, and a
// constructor names its parameters after the parts. A field named `x` was a
// second `x` beside the constructor's local (`no new variables on left side
// of :=`), and a keyword was a parameter list that does not parse. A part
// keeps its name where it is free, a keyword takes `_` after it, and the
// local gives way to the parameter; `GetBy` passes them on as they are.
func TestAParameterNamedAsGoNamesItsOwn(t *testing.T) {
	got, err := run(t, &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"apptest/spool.proto", "apptest/spool_svc.g.proto"},
		Parameter:      proto.String("module=github.com/protobuf-orm/protoc-gen-orm-go,query.namer=query.g.go"),
		ProtoFile:      files(apptest.File_apptest_spool_svc_g_proto),
	})
	if err != nil {
		t.Fatalf("run: %s", err)
	}
	for _, want := range []string{
		"func SpoolByReel(x string, type_ string, range_ string, default_ *TenantRef) *SpoolRef {\n" +
			"\tx_ := &SpoolRefByReel{}\n" +
			"\tx_.SetX(x)\n" +
			"\tx_.SetType(type_)\n" +
			"\tx_.SetRange(range_)\n" +
			"\tx_.SetDefault(default_)\n" +
			"\treturn SpoolRef_builder{Reel: x_}.Build()\n" +
			"}\n",
		"func SpoolGetByReel(x string, type_ string, range_ string, default_ *TenantRef) *SpoolGetRequest {\n" +
			"\treturn SpoolGetRequest_builder{Ref: SpoolByReel(x, type_, range_, default_)}.Build()\n" +
			"}\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the helpers do not say\n%s", want)
		}
	}
}

// A parameter is not named as anything the body names otherwise -- here the
// builder `ReelRef_builder` the constructor builds with, and `ReelByUnit`,
// which `GetBy` calls -- and is renamed as a keyword is where it would hide
// it, in that function and in no other: a parameter's scope is its body, so
// `ReelByUnit` may be the name of a parameter of `ReelByUnit` itself. A part
// whose name is free keeps it even where another part is renamed to it
// (`type_`), and the renamed one takes another `_`; and the local takes as
// many as it needs to meet no parameter (`x__`).
func TestAParameterDoesNotHideWhatTheBodyNames(t *testing.T) {
	str := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name:     proto.String(name),
			Number:   proto.Int32(number),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			JsonName: proto.String(fmt.Sprintf("f%d", number)),
		}
	}
	key := &descriptorpb.FieldOptions{}
	proto.SetExtension(key, ormpb.E_Field, ormpb.FieldOptions_builder{Key: proto.Bool(true)}.Build())
	id := str("id", 1)
	id.Options = key

	parts := []string{"type", "type_", "ReelRef_builder", "ReelByUnit", "x", "x_"}
	fields := []*descriptorpb.FieldDescriptorProto{id}
	refs := []*ormpb.Ref{}
	for i, name := range parts {
		n := int32(i + 2)
		fields = append(fields, str(name, n))
		refs = append(refs, ormpb.Ref_builder{Name: name, Number: n}.Build())
	}
	o := &descriptorpb.MessageOptions{}
	proto.SetExtension(o, ormpb.E_Message, ormpb.MessageOptions_builder{
		Rpc: ormpb.RpcOptions_builder{Get: &ormpb.RpcGet{}}.Build(),
		Indexes: []*ormpb.Index{ormpb.Index_builder{
			Name:   proto.String("unit"),
			Refs:   refs,
			Unique: proto.Bool(true),
		}.Build()},
	}.Build())
	file := &descriptorpb.FileDescriptorProto{
		Name:        proto.String("t/reel.proto"),
		Package:     proto.String("t"),
		Dependency:  []string{"orm.proto"},
		Syntax:      proto.String("editions"),
		Edition:     descriptorpb.Edition_EDITION_2023.Enum(),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/t")},
		MessageType: []*descriptorpb.DescriptorProto{{Name: proto.String("Reel"), Field: fields, Options: o}},
	}

	got, err := run(t, &pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"t/reel.proto"},
		Parameter:      proto.String("query.namer=query.g.go"),
		ProtoFile:      append(files(ormpb.File_orm_proto), file),
	})
	if err != nil {
		t.Fatalf("run: %s", err)
	}
	for _, want := range []string{
		"func ReelByUnit(type__ string, type_ string, ReelRef_builder_ string, ReelByUnit string, x string, x_ string) *ReelRef {\n" +
			"\tx__ := &ReelRefByUnit{}\n" +
			"\tx__.SetType(type__)\n" +
			"\tx__.SetType_(type_)\n",
		"\treturn ReelRef_builder{Unit: x__}.Build()\n",
		"func ReelGetByUnit(type__ string, type_ string, ReelRef_builder string, ReelByUnit_ string, x string, x_ string) *ReelGetRequest {\n" +
			"\treturn ReelGetRequest_builder{Ref: ReelByUnit(type__, type_, ReelRef_builder, ReelByUnit_, x, x_)}.Build()\n" +
			"}\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the helpers do not say\n%s\nthey say\n%s", want, got)
		}
	}
}

// keyed is an entity of package t with a Get: a string field for each of
// `fields`, the first of them the key and the others unique, and beside them
// the field `lot`, which a unique index for each of `indexes` is over.
func keyed(name string, fields []string, indexes ...string) *descriptorpb.DescriptorProto {
	m := &descriptorpb.DescriptorProto{Name: proto.String(name), Options: &descriptorpb.MessageOptions{}}
	add := func(name string, opts *ormpb.FieldOptions) int32 {
		n := int32(len(m.Field) + 1)
		f := &descriptorpb.FieldDescriptorProto{
			Name:     proto.String(name),
			Number:   proto.Int32(n),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			JsonName: proto.String(fmt.Sprintf("f%d", n)),
			Options:  &descriptorpb.FieldOptions{},
		}
		proto.SetExtension(f.Options, ormpb.E_Field, opts)
		m.Field = append(m.Field, f)
		return n
	}
	for i, f := range fields {
		if i == 0 {
			add(f, ormpb.FieldOptions_builder{Key: proto.Bool(true)}.Build())
		} else {
			add(f, ormpb.FieldOptions_builder{Unique: proto.Bool(true)}.Build())
		}
	}

	o := ormpb.MessageOptions_builder{Rpc: ormpb.RpcOptions_builder{Get: &ormpb.RpcGet{}}.Build()}
	if len(indexes) > 0 {
		lot := add("lot", &ormpb.FieldOptions{})
		for i, name := range indexes {
			o.Indexes = append(o.Indexes, ormpb.Index_builder{
				Name:   proto.String(name),
				Number: proto.Int32(int32(100 + i)),
				Refs:   []*ormpb.Ref{ormpb.Ref_builder{Name: "lot", Number: lot}.Build()},
				Unique: proto.Bool(true),
			}.Build())
		}
	}
	proto.SetExtension(m.Options, ormpb.E_Message, o.Build())
	return m
}

// protoFile is a file of the entities `ms`, whose proto package is the
// directory it is in and whose Go package is example.com/<that>.
func protoFile(path string, ms ...*descriptorpb.DescriptorProto) *descriptorpb.FileDescriptorProto {
	pkg, _, _ := strings.Cut(path, "/")
	return &descriptorpb.FileDescriptorProto{
		Name:        proto.String(path),
		Package:     proto.String(pkg),
		Dependency:  []string{"orm.proto"},
		Syntax:      proto.String("editions"),
		Edition:     descriptorpb.Edition_EDITION_2023.Enum(),
		Options:     &descriptorpb.FileOptions{GoPackage: proto.String("example.com/" + pkg)},
		MessageType: ms,
	}
}

// A helper's name is its entity's and its key's put together, and two keys
// that come to one are refused, both named. The second was dropped: with User
// first, UserGet.Ref called a function that answers a *UserGetRequest and did
// not compile; with UserGet first, User silently had no UserGetByX; and an
// index named as a field but for its case had its Ref set the field.
func TestTwoKeysOfOneHelperNameAreRefused(t *testing.T) {
	user := keyed("User", []string{"x"})
	userGet := keyed("UserGet", []string{"x"})
	for _, c := range []struct {
		desc  string
		files []*descriptorpb.FileDescriptorProto
		want  string // empty where it is written
	}{
		{
			"two entities", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", user, userGet)},
			"t.UserGet: UserGetByX, the helper for its key x, is the helper for the key x of t.User already; name one of the entities, or one of the two keys, otherwise",
		},
		{
			"the other first", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", userGet, user)},
			"t.User: UserGetByX, the helper for its key x, is the helper for the key x of t.UserGet already; name one of the entities, or one of the two keys, otherwise",
		},
		{
			"in two files", []*descriptorpb.FileDescriptorProto{protoFile("t/user.proto", user), protoFile("t/user_get.proto", userGet)},
			"t.UserGet: UserGetByX, the helper for its key x, is the helper for the key x of t.User already; name one of the entities, or one of the two keys, otherwise",
		},
		{
			"a field and an index", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", keyed("Item", []string{"id", "serial"}, "Serial"))},
			"t.Item: ItemBySerial, the helper for its unique index Serial, is the helper for its unique field serial already; name the index otherwise",
		},
		{
			"the key and a field", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", keyed("Item", []string{"id", "Id"}))},
			"t.Item: ItemById, the helper for its unique field Id, is the helper for its key id already; name the unique field otherwise",
		},
		{
			"two indexes", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", keyed("Item", []string{"id"}, "by_lot", "byLot"))},
			"t.Item: ItemByByLot, the helper for its unique index byLot, is the helper for its unique index by_lot already; name one of them otherwise",
		},
		{
			"names that only resemble each other", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", user, keyed("UserGet", []string{"y", "serial"}, "serials"))},
			"",
		},
		{
			"one name in two packages", []*descriptorpb.FileDescriptorProto{protoFile("t/x.proto", user), protoFile("u/x.proto", userGet)},
			"",
		},
	} {
		t.Run(c.desc, func(t *testing.T) {
			req := &pluginpb.CodeGeneratorRequest{
				Parameter: proto.String("query.namer=query.g.go"),
				ProtoFile: append(files(ormpb.File_orm_proto), c.files...),
			}
			for _, f := range c.files {
				req.FileToGenerate = append(req.FileToGenerate, f.GetName())
			}
			_, err := run(t, req)
			if c.want == "" {
				if err != nil {
					t.Errorf("refused: %s", err)
				}
				return
			}
			if want := "run query app: " + c.want; err == nil || err.Error() != want {
				t.Errorf("got  %v\nwant %q", err, want)
			}
		})
	}
}

// Entities of two Go packages in one run have a store each, the one each has
// when its package is run alone, as buf's default strategy runs it. It was one
// store in the first's package, which named the services of both as its own and
// did not compile: `undefined: PetServiceServer`. The files are given as buf
// gives them, sorted by path, with the packages interleaved.
func TestAStoreIsOfOneGoPackage(t *testing.T) {
	inA := protoFile("a/user.proto", keyed("User", []string{"id"}))
	inB := protoFile("b/pet.proto", keyed("Pet", []string{"id"}))
	alsoA := protoFile("c/visit.proto", keyed("Visit", []string{"id"}))
	alsoA.Options.GoPackage = inA.Options.GoPackage

	// The edge of an entity of b to one of a, which has b import a.
	owner := &descriptorpb.FieldOptions{}
	proto.SetExtension(owner, ormpb.E_Edge, &ormpb.EdgeOptions{})
	inB.Dependency = append(inB.Dependency, "a/user.proto")
	inB.MessageType[0].Field = append(inB.MessageType[0].Field, &descriptorpb.FieldDescriptorProto{
		Name:     proto.String("owner"),
		Number:   proto.Int32(9),
		Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
		Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
		TypeName: proto.String(".a.User"),
		JsonName: proto.String("owner"),
		Options:  owner,
	})

	stores := func(t *testing.T, fs ...*descriptorpb.FileDescriptorProto) map[string]string {
		t.Helper()
		req := &pluginpb.CodeGeneratorRequest{
			Parameter: proto.String("query.namer=query.g.go"),
			ProtoFile: append(files(ormpb.File_orm_proto), inA, inB, alsoA),
		}
		for _, f := range fs {
			req.FileToGenerate = append(req.FileToGenerate, f.GetName())
		}
		h := Handler{}
		p, err := options(&h).New(req)
		if err != nil {
			t.Fatalf("protogen: %s", err)
		}
		if err := h.Run(p); err != nil {
			t.Fatalf("run: %s", err)
		}
		vs := map[string]string{}
		for _, f := range p.Response().GetFile() {
			if strings.HasSuffix(f.GetName(), "store.g.go") {
				if _, ok := vs[f.GetName()]; ok {
					t.Errorf("%s was written twice", f.GetName())
				}
				vs[f.GetName()] = f.GetContent()
			}
		}
		return vs
	}

	got := stores(t, inA, inB, alsoA)
	want := stores(t, inA, alsoA)
	maps.Copy(want, stores(t, inB))
	if g, w := slices.Sorted(maps.Keys(got)), []string{"example.com/a/store.g.go", "example.com/b/store.g.go"}; !slices.Equal(g, w) {
		t.Errorf("stores = %q, want %q", g, w)
	}
	for name, w := range want {
		if got[name] != w {
			t.Errorf("%s is not what its package has alone; got\n%s\nwant\n%s", name, got[name], w)
		}
	}

	a, b := got["example.com/a/store.g.go"], got["example.com/b/store.g.go"]
	for _, name := range []string{"User", "Visit"} {
		if !strings.Contains(a, name+"ServiceServer") || strings.Contains(b, name+"ServiceServer") {
			t.Errorf("%s is not in the store of a alone", name)
		}
	}
	if !strings.Contains(b, "PetServiceServer") || strings.Contains(a, "PetServiceServer") {
		t.Error("Pet is not in the store of b alone")
	}
}

// Box and BoxServer meet in one store (see
// TestTwoEntitiesTheStoreGivesOneNameAreRefused) and not in two; an entity
// that meets the store's own names is refused in whichever package it is.
func TestEntitiesOfTwoGoPackagesDoNotMeet(t *testing.T) {
	generate := func(b string) error {
		_, err := run(t, &pluginpb.CodeGeneratorRequest{
			FileToGenerate: []string{"a/x.proto", "b/x.proto"},
			Parameter:      proto.String("query.namer=query.g.go"),
			ProtoFile: append(files(ormpb.File_orm_proto),
				protoFile("a/x.proto", keyed("Box", []string{"id"})),
				protoFile("b/x.proto", keyed(b, []string{"id"}))),
		})
		return err
	}
	for _, name := range []string{"BoxServer", "Box"} {
		if err := generate(name); err != nil {
			t.Errorf("a.Box and b.%s: refused: %s", name, err)
		}
	}
	const want = "b.Next: the generated Overlay has a method named after each entity, and Next is already a method of the generated Overlay; name the entity otherwise"
	if err := generate("Next"); err == nil || err.Error() != want {
		t.Errorf("got  %v\nwant %q", err, want)
	}
}
