# Helping out

**Found a problem?** [Open an issue](https://github.com/Edx-X11/Thistle-Mail/issues) with your system, the version (in Settings), the provider, and what it said. Leave out addresses, passwords and anything from your mail.

**A provider is missing or its servers have moved?** They're in `internal/engine/providers.go` and `internal/engine/more.go`. Change the line, then run:

```sh
go run ./tests/providers                       # does the server answer?
go run ./tools/providers > wiki/Providers.md   # the guide's list
```

**Changing the code?** [Building](wiki/Building.md) says where everything is. Before you send it, `go vet ./... && go test ./...` and `node tests/scripts.mjs` should pass. It has to work with Go 1.20 too, for the legacy builds. No dependencies, please.

Files in `web/thistle/` come from the [Thistle browser](https://github.com/Edx-X11/Thistle), so change them there.
