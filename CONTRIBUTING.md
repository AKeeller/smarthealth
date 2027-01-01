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

Choose an unused version with three decimal components (`MAJOR.MINOR.PATCH`).
Set `version` to that number without the leading `v` and build locally.

```sh
make packages VERSION="${version:?Set version to the new release number}"
```

Inspect the packages in `dist/`. On a clean, reviewed commit, sign the tag
and push it to publish the release.

```sh
tag="v${version:?Set version to the new release number}"
git tag -s "$tag" -m "$tag" && git push origin "$tag"
```

The release workflow runs CI before publishing the four Debian packages,
four standalone archives, SHA-256 manifest and generated notes on GitHub
Releases. Publication to [the APT repository](https://github.com/AKeeller/apt)
requires a separate manifest update and signing approval.
