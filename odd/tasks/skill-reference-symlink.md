# Feature: ship monster-design-rules reference as a real file

## Objective

Make the monster-design-rules skill reference install intact from every install path
(release archive via `grimorio update`, and `install.sh`).

## Problem

`skills/monster-design-rules/references/dnd-monster-design-rules.md` was a symlink to
`../../../docs/dnd-monster-design-rules.md`. `docs/` is not bundled in release archives, so
every install path broke:

1. GoReleaser archives the entry as a symlink; `extractTarGz` skips symlink entries
   (intentionally, for security), so `grimorio update skills` never installs the reference.
2. `install.sh` copies with `cp -Rf`, which preserves symlinks; the target `docs/` is not
   installed, so the reference lands dangling in `~/.config/opencode/skills` and the plugin dir.

Result: the installed `monster-design-rules` skill advertised a reference file that did not exist.

## Why

Users got a broken `references/` path in the installed skill. The reference has to be a real
file inside the shipped tree.

## Scope

- `skills/monster-design-rules/references/dnd-monster-design-rules.md` (symlink → real file).
- Root Go test guarding parity with `docs/dnd-monster-design-rules.md` and no symlinks under
  shipped asset dirs (`agents/`, `skills/`).
- `install.sh` skill copy flags (dereference symlinks) + install script test.

Out of scope: skill prose, `docs/`, archive format, `install.ps1`.

## Tasks

- [x] T1 — Replace the symlink with the real content of `docs/dnd-monster-design-rules.md`.
- [x] T2 — Add tests: skill reference equals docs source; no symlinks under `agents/` and `skills/`.
- [x] T3 — `install.sh`: copy skills with symlink dereferencing (`cp -RfL`) and cover it with a test.
- [x] T4 — Verify (`go test`, `sh -n install.sh`, `gofmt`), commit, merge to `main`.
      Work-unit commit `4fea0dd`.

## Delivery strategy

Single work-unit commit on `fix/skill-reference-symlink`, merged to `main` as requested.

## Verification evidence

- `go test . ./scripts ./cmd/grimorio/commands/update/` → all pass
  (new `TestMonsterDesignReferenceMatchesDocsSource`, `TestShippedAssetsHaveNoSymlinks`,
  `TestInstallSh_DereferencesSkillSymlinks`).
- `go test $(go list ./... | grep -v '/cmd/')` → all packages pass.
- `gofmt -l` → new/modified Go files clean (pre-existing unformatted files untouched).
- `sh -n install.sh` → POSIX syntax OK.
- Release archive check (v5.9.0): entry was `lrwxrwxrwx ... -> ../../../docs/dnd-monster-design-rules.md`;
  with the real file the archive now contains a regular file and extraction installs it.
