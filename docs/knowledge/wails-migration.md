---
type: "operations"
title: "Wails migration checklist"
tags: ["wails", "compatibility", "native-testing", "releases"]
status: "stable"
generated:
  by: "human:george"
  at: "2026-12-27T00:00:00Z"
---

# Wails migration checklist

1. Inspect the last shipped archives before changing the build. Record target architecture, executable names and paths, bundle identity, compiler, OS floors, signature mode and checksum filenames. Kino v0.2.8 ships three archives with matching SHA-256 sidecars. Its Apple Silicon executable reports Go 1.26.0 and a Mach-O minimum of 11.0. Go 1.26 provides a supported floor of macOS 12. [Shipped archives](https://github.com/georgebuilds/kino/releases/tag/v0.2.8) · [Go 1.26 ports](https://go.dev/doc/go1.26#ports)
2. Pin the same stable version in the Go module, CLI, and npm runtime. Switch bindings to `application.NewService`, adopt service startup and shutdown hooks, and regenerate TypeScript from Go on a clean tree. Check runtime event payloads and unsubscription, native dialog ownership and cancellation, clipboard and browser promise errors, and CSP in an actual renderer. [Wails migration guide](https://v3.wails.io/migration/v2-to-v3/) · [Wails 3.2.0](https://github.com/wailsapp/wails/releases/tag/v3.2.0)
3. Preserve the existing Linux GTK/WebKit pair with the Wails 3 `gtk3` tag when those libraries are the shipped prerequisites. Verify the compiled Linux executable links the intended libraries. On macOS, inspect both the plist and Mach-O minimum. Run Windows on an x64 runner with WebView2 and inspect the generated PE metadata. Trial Go 1.27 with a separate build before deciding whether to drop Monterey.
4. Share native packaging and release staging between pull-request CI and the release workflow. Keep existing archive names, archive members, and SHA-256 sidecars so shipped clients can discover the staged release. Use temporary copies to test installation and checksum rejection. Dry-run release assembly with the actual artifacts to verify sidecars and default Markdown without publishing. macOS additionally needs an extracted signature check, a same-volume bundle swap and a relaunch check.
5. Run native paths against temporary profiles, including an earlier schema, an already-initialized profile, a missing MRU path and names containing spaces, Unicode and URI characters valid for the host. Open, close, reopen and move the fixture. Confirm CSV and OFX/QFX imports and duplicate handling. Exercise frontend forms in a real browser against the generated bridge and confirm desktop-only behavior in the native WebView.
6. For Degu, repeat the package comparison against its releases and cover independent roots opening side by side, activation of an existing window for the same root, and CLI use beside the desktop build. Verify media loads with embedded assets and the native file and URL APIs on each system. Carry over the packaging and generation checks, then design Degu-specific SQLite and media fixtures.

Kino’s Chromium test found that the Wails server’s clipboard call can resolve while the browser clipboard stays empty. Kino selects the Wails clipboard in desktop mode and the Web Clipboard API in browser mode. The test reads the clipboard after copying a report.

## Dependency trials

Kino main at `38388af2251a26acf8b5f72783cf8174a79d3538` used Wails 2.17.1, VueUse 14.3.0, Babel types 7.29.17, Pinia 3.0.4, Vue Router 5.0.7, TypeScript 6.0.3 and `vue-tsc` 3.2.9.

- TypeScript 7.1.2 with stable `vue-tsc` 3.4.5 on Node 22.23.5 installs, then `vue-tsc --noEmit` fails before SFC checking with `ERR_PACKAGE_PATH_NOT_EXPORTED` for `typescript/lib/tsc`. Keep TypeScript 6 and its Dependabot major exclusion until the supported Vue build checks SFCs on TypeScript 7. [Vue Language Tools tracking issue](https://github.com/vuejs/language-tools/issues/5381) · [Vue Language Tools 3.4.5](https://github.com/vuejs/language-tools/releases/tag/v3.4.5)
- VueUse 15.1.0 at `047368ba53dfe06eff032221f47e33f6fdb5d4f9` and Babel types 8.1.5 at `7661ca8df8c05083bbeccb72af4983e008608d8f` had three green checks each on their bot PRs. They are independent of the Wails migration. [VueUse PR](https://github.com/georgebuilds/kino/pull/16) · [Babel PR](https://github.com/georgebuilds/kino/pull/17)
- Pinia 4.1.0 at `00b4600f277b70e57388b6bcf58931310d755c0f` failed the frontend install check. A frozen install of its manifest and lockfile reproduced `ERESOLVE`. Vue Router 5.0.7 declares `pinia@^3.0.4` as an optional peer. The current Vue Router 5.7.7 accepts both Pinia majors. A coordinated Router and Pinia trial can proceed separately. [Pinia PR](https://github.com/georgebuilds/kino/pull/18) · [Failed CI job](https://github.com/georgebuilds/kino/actions/runs/47875096686/job/146824528912)

## Related

- [Architecture](architecture.md)
- [Releases and Auto-Updates](release-and-updates.md)
- [Storage and Budget Math](storage.md)
