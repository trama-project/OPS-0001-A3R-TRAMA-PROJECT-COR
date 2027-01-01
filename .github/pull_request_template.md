## What changed

## Why

## Tests

- [ ] `go vet ./...` and `GOOS=windows go vet ./...`
- [ ] `go test ./...`
- [ ] `go build ./...`
- [ ] `gofmt -l .` is empty

## Contract

- [ ] Grammar and file formats are unchanged, or the SPEC, migrations and docs are updated
- [ ] New messages are in `internal/i18n` (en and es)
- [ ] Code-repo writes go through `internal/guard`
- [ ] No network in tests; no execution of imported content
