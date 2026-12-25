# protoc-gen-orm-go

A `protoc`/`buf` plugin that generates **Go helper code** for
[protobuf-orm](https://github.com/protobuf-orm/protobuf-orm) entities: ergonomic
constructors and conversions around the generated message types, plus the gRPC
server/client wiring that ties an entity's service together.

It is meant to run *after* [protoc-gen-orm-service](../protoc-gen-orm-service)
(which emits the `.proto` services) and `protoc-gen-go` / `protoc-gen-go-grpc`
(which emit the Go message and gRPC stubs). This plugin adds the convenience
layer on top.

## What it generates

Two outputs:

### 1. Query helpers — `<name>.g.go` (one per source file)

For each entity it emits methods and constructors on the generated types:

```go
func (x *User) Ref() *UserRef                                    // value  → ref
func (x *UserRef) Pick() *UserGetRequest                         // ref    → get-request
func (x *User) Pick() *UserGetRequest                            // value  → get-request
func (x *UserRef) Picks(v *User) bool                            // does this ref match v?
func (x *UserGetRequest) WithSelect(f func(s *UserSelect)) *UserGetRequest

func (x *User) MarshalJSON() ([]byte, error)                     // via protojson
func (x *User) UnmarshalJSON(b []byte) error

// one constructor pair per key / unique index:
func UserById(v []byte) *UserRef
func UserGetById(v []byte) *UserGetRequest
func UserByAlias(alias string, tenant *TenantRef) *UserRef
func UserGetByAlias(alias string, tenant *TenantRef) *UserGetRequest
```

They are written for an entity whose verbs name a row by its Ref: Get, Patch,
Apply or Erase. The ones that answer or take a `<Entity>GetRequest` or a
`<Entity>Select` (`Pick`, `WithSelect`, `<Entity>GetBy…`) are written only
where the entity has a Get, because
[protoc-gen-orm-service](../protoc-gen-orm-service) writes those messages for
the Get and nothing else. An entity with writes and no Get has `Ref`, `Picks`
and `<Entity>By…`.

A constructor by an index takes a parameter for each of its parts, named after
the part. Where that name is not free -- a Go keyword, or a name the body uses
for something else -- the parameter has `_` after it, as many as it takes:
`SpoolByReel(x string, type_ string, …)`. A local of the body gives way to a
parameter, rather than the other way round.

A constructor's name is the entity's, `By` or `GetBy`, and the key's in camel
case, put together, so two keys can come to one name: the key `x` of `User`, for
its `UserGetByX`, and the key `x` of an entity `UserGet` in the same Go package,
for its own; or a unique field `serial` and a unique index `Serial` of one
entity. Generation fails then, naming both and what to rename.

### 2. Store wiring — `store.g.go` (one per Go package)

Aggregates the gRPC service of every entity of a Go package into a single
registration surface:

```go
type Server interface { User() UserServiceServer; Tenant() TenantServiceServer; ... }
func RegisterServer(g *grpc.Server, s Server)
type UnimplementedServer struct{ ... }
type StaticServer struct{ UserServer ...; TenantServer ...; ... }

type Client interface { User() UserServiceClient; ... }
func NewClient(c *grpc.ClientConn) Client
```

A run over entities of several Go packages writes a `store.g.go` in each, with
the entities of that package: a server of all of them calls each package's
`RegisterServer`. That is what buf's default strategy, a run for each directory,
gives a schema with a directory for each package, and `strategy: all` gives the
same. One store for them all would have to import every one of the packages from
within one of them, and an edge between two packages is an import already, which
makes that a cycle.

### 3. The stack — also `store.g.go`

A `Server` is meant to be wrapped: one implementation runs the queries and every
other one sits in front of it to add a behaviour of its own. The same handful of
pieces makes that work, and they are emitted here because every one of them is
spelled in terms of the generated `Server` — an app that wrote them itself would
write this file.

```go
type Middleware interface { Next() Server }
func Iter(s Server) iter.Seq[Server]
func Find[T any](s Server) (T, bool)
func SinkOf(s Server) Server

type Overlay struct{ Server }          // embed to implement only what you override
func NewOverlay(next Server) Overlay

type Builder interface { Build(next Server) (Server, error) }
type BuilderFunc func(next Server) (Server, error)
func Build(sink Server, mws ...Builder) (Server, error)
```

`Overlay` is why these cannot live in a shared module instead: it has to embed
`Server` to promote the services a layer does not override, and Go does not
allow embedding a type parameter. Naming `Server` means living where `Server`
lives. They add `iter` and `fmt` to the package's imports and nothing else.

**`Find` takes any type on purpose.** A stack is asked two different questions —
"which layer is the bare server", naming a concrete type, and "who here has a
database", naming a one-method interface — and a constraint of `Server` would
admit only the first, since a one-method interface does not implement `Server`.
That is what lets a capability be *found* rather than declared: a layer holding
something the others need does not have to put a method on `Server`, which would
force every layer, every `Overlay` and every helper above to be rewritten to
match. The price is that a `T` no server could ever be is a legal question with
a false answer.

## Usage

```yaml
version: v2
plugins:
  - local: [go, run, github.com/protobuf-orm/protoc-gen-orm-go]
    out: .
    opt:
      - module=github.com/your/module
      - query.namer={{ .Name }}.g.go
```

Options:

| Option         | Default              | Meaning                                          |
| -------------- | -------------------- | ------------------------------------------------ |
| `store.name`   | `store.g.go`         | Output filename of the server/client wiring.     |
| `query.namer`  | `{{ .Name }}.g.go`   | Go text/template for the per-file query helpers. |
| `default_api_level`, `apilevelM<file>` | `API_OPAQUE` | The API protoc-gen-go generates the messages with, given as protoc-gen-go takes it. |

The helpers call the accessors protoc-gen-go wrote, and protoc-gen-go does not
always name them `Get`, `Set` and `Has` before the field's name: a field named
`build` is `GetBuild_`, and `Build_` in a builder, and with the hybrid API a
field whose getter would be another field's name gets an underscore inside
(`Get_Label` beside `get_label`). This plugin asks protogen for those names, as
protoc-gen-go does, and the answer depends on the API level, which is an option
of protoc-gen-go's. The opaque API is assumed where nothing says otherwise, so a
schema on it needs nothing here; one on the hybrid API gives this plugin the
same `default_api_level` or `apilevelM…` it gives protoc-gen-go. An `api_level`
feature in the schema is read by both by itself. The open API has no setters
and no builders, which the helpers need, and generation fails saying so.

## Structure

```
main.go                 flag parsing; wires protogen → Handler
handler.go              parses files into a graph.Graph, runs the Store + Query apps
apps/store/app/         generates store.g.go (Server/Client/registration)
apps/query/app/
  app.go                per-file driver
  work.go               type/import bookkeeping (useGoType, useGoTypeOf)
  x-ref.go              Ref()/By<Key>() constructors  (uses Type().Decay())
  params.go             the names of a constructor's parameters and locals
  x-pick.go             Pick()/Picks()/Select helpers (uses Type().Decay())
  x-select.go           WithSelect fluent builder
  x-json.go             Marshal/UnmarshalJSON
internal/names/         what protoc-gen-go called a field's accessors, asked of protogen
internal/strs/          protobuf name-casing helpers (vendored from protobuf-go)
```

Type mapping goes through the library's `graph.GoType`/`GoTypeOf` and
`Type.Decay()`. Note `Decay()` now folds `TYPE_ENUM` into the integer category,
so an enum-typed ref field generates a `v != 0` presence check rather than the
(invalid) `v != nil`. A bool has no zero to check, since a false is a value: a
bool with presence is checked with its `Has…`, and one without is always there.
An integer or a float in an index of more than one field is checked the same
way, since a zero there is a value too; one that is the whole key is still
checked with `v != 0`, and a bool without presence that is the whole key with
`v`. An enum is checked with `v != 0` everywhere, since its
zero is the unspecified value. An index is set only when one of its parts says
so: where no part can (every part an integer, float or bool without presence),
it is set when any part is not its zero, so the row at all zeros is not named by
it.

## Development

```sh
buf generate     # regenerate apptest fixtures
go build ./...
go test ./...
```
