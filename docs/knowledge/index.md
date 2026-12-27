---
okf_version: "0.3"
title: "kino Knowledge Bundle"
description: "Architecture, SQLite storage invariants, budget math, release pipeline, and auto-updater security for kino."
x-knopher:
  require_version: "0.3"
  require_root_fields: [title, description]
  require_fields: [title, tags, generated.at]
  require_extension_prefix: true
  check_orphans: true
  check_index_coverage: true
  fail_on_unresolved: true
---

# kino Knowledge Bundle

Authoritative repository documentation for `kino`, a local-first personal finance desktop application built with Go, Wails v3, Vue 3, and SQLite.

- [Activity Log](log.md)

## Concepts

- [Architecture](architecture.md)
- [Storage and Budget Math](storage.md)
- [Releases and Auto-Updates](release-and-updates.md)
- [Wails migration checklist](wails-migration.md)
