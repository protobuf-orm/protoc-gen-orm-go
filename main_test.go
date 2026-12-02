package main

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/protobuf-orm/protobuf-orm/ormpb"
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
