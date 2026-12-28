# super-code Go module

Module `github.com/alepar/super-code` (rooted at `go.mod` in the repository root): the `super-code` workflow client (`go/superauto`, `go/cmd/super-code`, `go/evals`).
It requires the generic engine `github.com/alepar/super` at a released version, pinned in `go.mod`.
An engine change reaches this module only when the pin is bumped (`go get github.com/alepar/super@vX.Y.Z && go mod tidy`); the engine CHANGELOG's Upgrading section is the migration guide for that bump.
Unreleased engine work (on engine main or a branch) reaches it only through a new engine tag or a local `go.work`.

To develop the engine and this module together, use an uncommitted `go.work` at the repository root (git-ignored) instead of editing `go.mod`:

```sh
go work init . /path/to/super
```

Keep `go.work` in the repository root rather than exporting `GOWORK`: tests build fixture modules in temporary directories, and an exported `GOWORK` reaches those child builds and breaks them. With `go.work` present every `go` command in this repository, including the gate, builds against that engine checkout; `GOWORK=off` builds against the pin.

`bash go/scripts/test` is Go green: `go build`, `go vet`, `gofmt -l go` empty, `go test -count=1 ./...`. Its first line names the engine it resolved (`engine: <module> <version or (workspace)> <dir>`).

The live eval tier builds `./go/cmd/super-code` and runs `super-code eval tinycalc prepare|verify`.

Give an agent coordinator this launch instruction, for every harness:

> Follow `wf next` and start the children it offers. Ask for help only when `wf next` explicitly requires a person, and wait for their reply. Leave finding tradeoffs and open report questions to the workflow and keep driving.
