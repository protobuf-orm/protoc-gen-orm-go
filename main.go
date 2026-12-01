package main

import (
	"flag"

	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/gofeaturespb"
)

func main() {
	h := Handler{}
	options(&h).Run(h.Run)
}

// options are protogen's, with the plugin's own flags given to `h` and the
// opaque API assumed.
//
// What this writes calls the accessors protoc-gen-go wrote, and their names
// depend on the API level a message is generated with, which is an option of
// protoc-gen-go and not of this plugin. The helpers need the hybrid or the
// opaque API, and the opaque one is assumed where nothing says otherwise, so
// that nobody has to repeat it here. protogen reads the options protoc-gen-go
// takes -- `default_api_level` and `apilevelM<file>` -- as it reads the
// `api_level` feature of a schema, so the same ones given to this plugin say
// otherwise.
func options(h *Handler) protogen.Options {
	flags := &flag.FlagSet{}
	flags.StringVar(&h.Store.Name, "store.name", "store.g.go", "output filename of server and client definitions")
	flags.StringVar(&h.Query.Namer, "query.namer", "{{ .Name }}.g.go", "golang text template for output filename of query utils")

	return protogen.Options{
		ParamFunc:       flags.Set,
		DefaultAPILevel: gofeaturespb.GoFeatures_API_OPAQUE,
	}
}
