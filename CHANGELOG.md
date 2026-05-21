# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- `display/` submodule that renders ADF to ANSI through a Glamour v2 fork, with colored status pills, mentions, panel headers, `textColor` spans, and underline marks.
- Self-referential links collapse to autolinks in the Markdown output.

### Fixed

- Task items keep `inlineCard`, `mention` and `emoji` children intact across the ADF <-> Markdown roundtrip; previously only the text of paragraph children survived.
- XML-wrapped blockquotes terminate with a blank line so the following block element starts on its own line; previously a directly attached list or paragraph could be mis-parsed (e.g. indented continuations read as a code block), breaking the Markdown -> ADF roundtrip.

## [0.1.0] - 2026-05-02

Initial public release. Roundtrip-safe converter between ADF and Markdown with placeholder-based preservation of non-editable nodes, typed node and mark kinds, a per-instance element registry, and a documented architecture (see `ARCHITECTURE.md`).

[Unreleased]: https://github.com/seflue/adf-converter/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/seflue/adf-converter/releases/tag/v0.1.0
