package main

import (
	"context"
	"fmt"

	"github.com/protobuf-orm/protobuf-orm/graph"
	"github.com/protobuf-orm/protobuf-orm/graph/gogen"
	storeapp "github.com/protobuf-orm/protoc-gen-orm-go/apps/store/app"
	"google.golang.org/protobuf/compiler/protogen"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/pluginpb"
)

type Handler struct {
	Store StoreOpts
	Query QueryOpts
}

func (h *Handler) Run(p *protogen.Plugin) error {
	p.SupportedEditionsMinimum = descriptorpb.Edition_EDITION_PROTO2
	p.SupportedEditionsMaximum = descriptorpb.Edition_EDITION_MAX
	p.SupportedFeatures = uint64(0 |
		pluginpb.CodeGeneratorResponse_FEATURE_PROTO3_OPTIONAL |
		pluginpb.CodeGeneratorResponse_FEATURE_SUPPORTS_EDITIONS,
	)

	ctx := context.Background()
	// TODO: set logger

	g := graph.NewGraph()
	if err := gogen.ParseFiles(ctx, g, p.Files); err != nil {
		return fmt.Errorf("parse entities: %w", err)
	}
	// Before anything is written: an entity named as a declaration of the
	// store's package, or after a member of a generated type with a method
	// per entity, or two the store gives one name in one place, make a
	// package that does not compile and says nothing of the names. See
	// storeapp.Refuse.
	if err := storeapp.Refuse(p, g); err != nil {
		return err
	}
	if err := h.Store.Run(ctx, p, g); err != nil {
		return fmt.Errorf("run store app: %w", err)
	}
	if err := h.Query.Run(ctx, p, g); err != nil {
		return fmt.Errorf("run query app: %w", err)
	}

	return nil
}
