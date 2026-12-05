# SDD ledger — plan: docs/superpowers/plans/2026-12-05-s7-ai-studio-point-control-themes.md

Ruling: No local Git worktree can be created because the execution container has no repository checkout and cannot resolve github.com — use the already isolated remote feature branch with compare-and-swap commits, and use GitHub Actions as the build/test runner — cost if wrong: iteration is slower and local reproductions are unavailable, so every claim must be backed by exact remote CI output.

Pre-flight: Task 1 produces the resultTable wrapper and visible-row double-click callback consumed by Task 2; compatible because the wrapper embeds widget.Table and reports the visible row index, leaving Task 2 to resolve the filtered mapping and open the control dialog. Task 3 is independent of Tasks 1–2. Task 4 depends on all feature outputs.

Task 1: started (BASE 0f85752db56bfd111b75977866844babd04b39cd; baseline GitHub Actions run 47511260250 passed on ubuntu-latest, macos-latest, and windows-latest).
