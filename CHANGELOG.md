# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Quality gates before any feature code: `scripts/check.sh` runs gofmt,
  go vet, staticcheck, the architecture test and `go test -race`, and fails
  below 100.0% statement coverage. CI runs it on Go 1.24, 1.26 and 1.27.
- `TestArch*` architecture rules (stdlib-only dependencies, contracts are
  interfaces, leaf packages, no debugging leftovers or `os.Exit`, justified
  panics and coverage markers), each proven against fixtures in
  `testdata/arch`.
- `PORTING.md`: conventions, stage plan and a per-file checklist for the port
  of Shieldon 3.x Core.
