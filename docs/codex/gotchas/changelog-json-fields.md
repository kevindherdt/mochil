---
title: changelog.json has no "added" key
created: 2026-12-02
updated: 2026-12-02
type: gotcha
tags: [gotcha]
sources: [internal/changelog/changelog.go, internal/web/android_distribution.go, internal/changelog/changelog.json]
confidence: high
---

# changelog.json has no "added" key

## The trap

Release notes are written into `internal/changelog/changelog.json` with the field
names `component`, `version`, `date`, `new`, `fixed`, `performance`, `changes`,
`tv` (`internal/changelog/changelog.go:15` and the tags at `:19-24`). There is no
`added` key. Go's JSON decoder drops unknown fields silently, so a bullet written
under `"added"` disappears from the wiki and the app with no error anywhere.

## Mechanism

Two separate consumers read the same struct: the compiled-in changelog
(`internal/changelog/changelog.go:12`) and the Android "what's new" payload, which
maps `new`/`fixes`/`performance`/`changes` explicitly
(`internal/web/android_distribution.go:96`). A misspelled key fails both, quietly.

## The check

After editing the JSON, confirm the entry decodes into the struct the way you meant
— the cheap check is that the release notes appear in the app's notes panel, and
the mechanical check is a test over the embedded JSON. Never trust the editor's
JSON validity check: the file was always valid JSON, the key was just wrong.

## Related

- [[settings-and-modules]] — the same failure shape: a strict reader plus a field
  that only exists on one side.
- [[overview]] — where release notes are served from.
