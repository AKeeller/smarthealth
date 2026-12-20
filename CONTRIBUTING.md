# Contributing to smarthealth

Keep collection in internal/smartctl, assessment in internal/health and
terminal formatting in internal/render. The CLI owns option parsing, JSON
and aggregate exit codes. Keep changes focused and sign commits with Git GPG.

For a new drive, identify the protocol and document the source of each
interpretation. Include an anonymized smartctl JSON subset with only the fields
needed to reproduce the case. Remove serial numbers, WWNs, unique device IDs,
timestamps, host paths and command lines. Record provenance in
[testdata](testdata/README.md) and label synthetic cases explicitly. Never
commit raw diagnostic dumps. Test missing values separately from zero values.

Run `make check` and `go test -race ./...`. For parser changes, also run
`go test ./internal/health -fuzz FuzzSnapshot -fuzztime 30s`. For intentional
output changes, run `UPDATE_GOLDEN=1 go test -count=1 ./internal/render`
and inspect the 40- and 80-column diffs. Explain behavior changes in the
policy document and update the man page for CLI changes.

## Releases

Build locally with `make packages VERSION=0.1.0` and inspect the packages.
On a clean, reviewed commit, maintainers can create and push a signed version
tag such as `git tag -s v0.1.0 -m v0.1.0` and `git push origin v0.1.0`.
Use vMAJOR.MINOR.PATCH with decimal components. The release workflow runs CI
before publishing the four Debian packages, four standalone archives, SHA-256
manifest and generated notes. A tag push publishes publicly on a public repo.
