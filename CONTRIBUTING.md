# Contributing to golib

golib collects the boilerplate the A-Novel backend services share, from server wiring to test
harnesses, so each service imports it instead of keeping its own copy.

Set up your machine with the [developer guide](https://a-novel-kit.github.io/stack/), and read the
[README](./README.md) first.
[Libraries](https://a-novel-kit.github.io/stack/architecture/#libraries) defines what a library is
and when one graduates. The Go practice every repository follows lives in
[Go](https://a-novel-kit.github.io/stack/practices/go),
[Go libraries](https://a-novel-kit.github.io/stack/practices/go-libraries) and
[Go testing](https://a-novel-kit.github.io/stack/practices/go-testing).

## The bar for additions

`golib` stays small. Its ideal end state is to disappear, with every service depending only on
external libraries. Duplicated boilerplate is real, and a shared home for it is worth a small
dependency, so each addition is a deliberate trade. Add something only when all of these hold:

- It is generic glue: no business logic, nothing A-Novel-specific in its core, the same in every
  caller. It needs no second consumer: services stop copying it once it lands here.
- No well-maintained library or standard package already does it. When one does, use it directly,
  even from a service, without a wrapper here.
- It cannot disappear instead. When the copied code is two lines, inlining it in each service beats
  a `golib` symbol.

A good addition is a small, dependency-light helper that services would otherwise copy and nothing
upstream covers, such as the `otel.Report*` span helpers, `postgres.WithinTx` or `config.LoadEnv`.
A sub-package that outgrows golib may
[graduate](https://a-novel-kit.github.io/stack/practices/go-libraries#graduate-a-package) to a
repository of its own, as [`jwt`](https://github.com/a-novel-kit/jwt) did.

## Package layout

Each sub-package covers one concern and imports on its own. Keep the coupling between sub-packages
to what the concern requires, so a service pulls in only what it uses.

A sub-package keeps its ready-made values apart from its mechanics. Its own files hold the
functions, and its `presets` directory holds pre-assembled configurations, as in `otel`, `postgres`
and `logging`. A `presets` directory declares the package `<parent>presets`, such as
`postgrespresets`, so two of them never collide in one import block.

`grpcf` carries a little generated code, from `grpcf/proto`. `pnpm generate` regenerates it with
`buf`, `pnpm lint:proto` lints the `.proto` files, and `pnpm format:proto` formats them.
[Protobuf](https://a-novel-kit.github.io/stack/practices/proto) holds the contract rules, which a
shared library follows strictly.

## Breaking changes

Services pin a released version, so every exported identifier, signature, error value and default
is a contract. A change that asks anything of its consumers adds its steps to
[`docs/migrations/NEXT.md`](./docs/migrations), which the release names after its version.
[Go libraries](https://a-novel-kit.github.io/stack/practices/go-libraries) explains how to rename or
remove an export without failing a consumer's build or lint.

## Run the PostgreSQL tests

The `postgres` packages wrap a real database, so their tests need one. They create and drop
databases and schemas on it, so point them at a throwaway server.

```bash
POSTGRES_PASSWORD="postgres"
podman run -d --name golib-postgres -e POSTGRES_PASSWORD="$POSTGRES_PASSWORD" \
  -p 5432:5432 docker.io/library/postgres:19
export POSTGRES_DSN="postgres://postgres:$POSTGRES_PASSWORD@localhost:5432/postgres?sslmode=disable"
a-novel test --type=go -y
```

Remove the server once done with `podman rm -f golib-postgres`.

## Questions?

[Open an issue](https://github.com/a-novel-kit/golib/issues) with logs and environment details.
