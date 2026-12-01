package names_test

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"

	"github.com/protobuf-orm/protoc-gen-orm-go/internal/names"
)

// artifact is a file with the fields whose accessors protoc-gen-go mangles:
// `build`, which the builder reserves, and `label` beside `get_label`, whose
// getter would be the other one's name. It is proto3, so `label` has no
// presence and its getter and setter are what clash.
func artifact() *descriptorpb.FileDescriptorProto {
	field := func(name string, number int32) *descriptorpb.FieldDescriptorProto {
		return &descriptorpb.FieldDescriptorProto{
			Name:     proto.String(name),
			Number:   proto.Int32(number),
			Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
			Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
			JsonName: proto.String(name),
		}
	}

	return &descriptorpb.FileDescriptorProto{
		Name:    proto.String("apptest/artifact.proto"),
		Package: proto.String("apptest"),
		Syntax:  proto.String("proto3"),
		Options: &descriptorpb.FileOptions{
			GoPackage: proto.String("example.com/apptest"),
		},
		MessageType: []*descriptorpb.DescriptorProto{{
			Name: proto.String("Artifact"),
			Field: []*descriptorpb.FieldDescriptorProto{
				field("build", 2),
				field("label", 3),
				field("get_label", 4),
			},
		}},
	}
}

// plugin is what protogen makes of a request for `artifact` with `param`.
func plugin(t *testing.T, opts protogen.Options, param string) *protogen.Plugin {
	t.Helper()
	p, err := opts.New(&pluginpb.CodeGeneratorRequest{
		FileToGenerate: []string{"apptest/artifact.proto"},
		Parameter:      proto.String(param),
		ProtoFile:      []*descriptorpb.FileDescriptorProto{artifact()},
	})
	if err != nil {
		t.Fatalf("protogen: %s", err)
	}
	return p
}

func field(t *testing.T, l *names.Lookup, name string) *protogen.Field {
	t.Helper()
	f, err := l.Field("apptest.Artifact", protoreflect.Name(name))
	if err != nil {
		t.Fatalf("field %s: %s", name, err)
	}
	if f == nil {
		t.Fatalf("field %s: the message is not found", name)
	}
	return f
}

func method(t *testing.T, l *names.Lookup, name string, method string) string {
	t.Helper()
	v, err := names.Method(field(t, l, name), method)
	if err != nil {
		t.Fatalf("%s of %s: %s", method, name, err)
	}
	return v
}

func TestHybridPutsAnUnderscoreInside(t *testing.T) {
	l := names.New(plugin(t, protogen.Options{}, "default_api_level=API_HYBRID").Files)

	for _, c := range []struct{ field, method, want string }{
		{"label", "Get", "Get_Label"},
		{"label", "Set", "Set_Label"},
		{"get_label", "Get", "GetGetLabel"},
		{"get_label", "Set", "SetGetLabel"},
		{"build", "Get", "GetBuild_"},
		{"build", "Set", "SetBuild_"},
	} {
		if got := method(t, l, c.field, c.method); got != c.want {
			t.Errorf("%s of %s = %s, want %s", c.method, c.field, got, c.want)
		}
	}
	if got := field(t, l, "build").BuilderFieldName(); got != "Build_" {
		t.Errorf("builder field of build = %s, want Build_", got)
	}
	if got := field(t, l, "label").BuilderFieldName(); got != "Label" {
		t.Errorf("builder field of label = %s, want Label", got)
	}
}

func TestOpaqueManglesOnlyBuild(t *testing.T) {
	l := names.New(plugin(t, protogen.Options{}, "default_api_level=API_OPAQUE").Files)

	for _, c := range []struct{ field, method, want string }{
		{"label", "Get", "GetLabel"},
		{"label", "Set", "SetLabel"},
		{"get_label", "Get", "GetGetLabel"},
		{"build", "Get", "GetBuild_"},
		{"build", "Set", "SetBuild_"},
	} {
		if got := method(t, l, c.field, c.method); got != c.want {
			t.Errorf("%s of %s = %s, want %s", c.method, c.field, got, c.want)
		}
	}
	if got := field(t, l, "build").BuilderFieldName(); got != "Build_" {
		t.Errorf("builder field of build = %s, want Build_", got)
	}
}

// The open API has getters and nothing else, so a setter is an error that says
// so rather than a name that is not there.
func TestOpenHasNoSetter(t *testing.T) {
	l := names.New(plugin(t, protogen.Options{}, "default_api_level=API_OPEN").Files)

	_, err := names.Method(field(t, l, "label"), "Set")
	if err == nil || !strings.Contains(err.Error(), "open API") {
		t.Errorf("err = %v, want one saying the open API has no setter", err)
	}
}

func TestAFieldThatIsNotThereNamesBoth(t *testing.T) {
	l := names.New(plugin(t, protogen.Options{}, "").Files)

	_, err := l.Field("apptest.Artifact", "nope")
	if err == nil || !strings.Contains(err.Error(), "apptest.Artifact") || !strings.Contains(err.Error(), `"nope"`) {
		t.Errorf("err = %v, want one naming the message and the field", err)
	}
}

// A message that is not among the input is a contract this run writes and the
// next one reads: not there yet, which is not an error.
func TestAMessageThatIsNotThereYet(t *testing.T) {
	l := names.New(plugin(t, protogen.Options{}, "").Files)

	f, err := l.Field("apptest.ArtifactRef", "build")
	if f != nil || err != nil {
		t.Errorf("f, err = %v, %v; want nil, nil", f, err)
	}
}
