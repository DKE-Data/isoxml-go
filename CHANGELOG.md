# Changelog

All notable changes to this library are recorded here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Versioning

Releases are tagged `vMAJOR.MINOR.PATCH`. While the library is below 1.0:

- A release that breaks the public API or changes documented behaviour bumps
  the minor version (`v0.1.0` → `v0.2.0`) and resets the patch version.
  Breaking entries are marked **Breaking** and say how to migrate.
- Every other release, with backward-compatible additions and fixes, bumps
  the patch version (`v0.2.0` → `v0.2.1`).

Releases up to and including `v0.0.6` predate this rule and shipped
breaking changes in patch releases; see the
[GitHub releases](https://github.com/DKE-Data/isoxml-go/releases) for them.

Every pull request that changes the library adds a line under
`Unreleased`. The release moves those lines under the new version heading.

## Unreleased

### Added

- CI for pull requests and `main`: `go vet`, `golangci-lint` and race-enabled
  tests.
- Real TASKDATA fixtures from seven producers under `testdata/`, with parse,
  round-trip and companion-file tests.

### Changed

- Errors from decimal, date-time and client NAME parsing wrap unexported
  sentinel errors; their messages are unchanged.
