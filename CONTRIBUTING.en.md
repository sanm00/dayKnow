# Contributing to DayKnow

[简体中文](CONTRIBUTING.md) | **English**

Bug reports, documentation fixes and code are welcome. For new commands, SDK compatibility, storage or outbound policy changes, consider describing your use case in [Issues](https://github.com/sanm00/dayKnow/issues) first. Report security issues [privately](SECURITY.en.md).

## Local development

Use Go 1.25+, Git, Make and Python 3. Run these commands from the repository root with a temporary library and synthetic notes to protect personal data.

```sh
make check build
go test -race ./...
python3 scripts/smoke.py bin/dk
export DAYKNOW_HOME="$(mktemp -d)"
bin/dk init
bin/dk import ./docs --scope project --dry-run
```

## Submitting changes

1. Branch from the latest main and keep each PR focused. Format changed Go files with `gofmt`.
2. Test success and failure paths. For imports, verify repeat runs, scope isolation and review state. Mock outbound services.
3. Update both languages and the changelog. Document compatibility with JSON clients, SDK users and existing libraries. Explain recovery for format changes.
4. Describe the motivation, verification commands and limitations in your PR. Exclude credentials, real notes, private paths, databases and build artifacts.

By contributing, you confirm that you can provide your changes under the [MIT license](LICENSE). Follow the [code of conduct](CODE_OF_CONDUCT.en.md).
