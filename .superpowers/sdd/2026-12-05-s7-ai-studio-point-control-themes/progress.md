# SDD ledger — plan: docs/superpowers/plans/2026-12-05-s7-ai-studio-point-control-themes.md

Ruling: No local Git worktree can be created because the execution container has no repository checkout and cannot resolve github.com — use the already isolated remote feature branch with compare-and-swap commits, and use GitHub Actions as the build/test runner — cost if wrong: iteration is slower and local reproductions are unavailable, so every claim must be backed by exact remote CI output.

Pre-flight: Task 1 produces the resultTable wrapper and visible-row double-click callback consumed by Task 2; compatible because the wrapper embeds widget.Table and reports the visible row index, leaving Task 2 to resolve the filtered mapping and open the control dialog. Task 3 is independent of Tasks 1–2. Task 4 depends on all feature outputs.

Task 1: started (BASE 0f85752db56bfd111b75977866844babd04b39cd; baseline GitHub Actions run 47511260250 passed on ubuntu-latest, macos-latest, and windows-latest).

Task 1: CI evidence so far — RED confirmed at commit 7020ad9 (go vet: undefined pointClickTracker); first implementation CI found a Go package-name collision with the existing desktop test helper, corrected by aliasing the Fyne desktop driver import. Latest full run at commit b426a0a3: Ubuntu passed; Windows UI package passed but the full Windows job exposed an existing recorder-test cleanup race: TestNearLimitLegacyUpgradeDoesNotExceed50MB calls Recorder.Close, which starts asynchronous archiveInactiveVolumes work, then TempDir cleanup can run before the .archiving worker finishes. Ruling: add waitForArchiveIdle to this test after Close — this is a test-lifecycle synchronization fix, does not change recorder production behavior or SQLite v1.6.0 — cost if wrong: adds up to 15 seconds to a Windows test if archive cleanup stalls.

Task 1: complete (commits 0f85752..51fbd9e, tests: GitHub Actions go vet -tags ci ./... + go test -race -tags ci -count=1 -timeout 15m ./... on ubuntu-latest, macos-latest, windows-latest → success; workflow run 47513772257).
