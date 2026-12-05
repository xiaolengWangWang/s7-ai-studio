# S7 AI Studio Point Control and Soft Themes Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use `superpowers:executing-plans` or `superpowers:subagent-driven-development`. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Add a safe double-click point-control dialog and ten persistent soft-color themes to S7 AI Studio.

**Architecture:** Wrap the existing Fyne result table with a small desktop double-click tracker while preserving its current single-click selection. Build a dedicated point-control dialog that captures the selected point and connection generation, then reuses the existing `PreviewWrite` and `Controller.VerifyWrite` path with fresh safety checks. Replace the three-mode appearance selector with a ten-palette registry that retains system-following, legacy preference migration, and platform font behavior.

**Tech Stack:** Go 1.26, Fyne v2.8.1, existing `internal/service.Controller`, existing SQLite driver `modernc.org/sqlite v1.60.1`.

**Spec:** `docs/superpowers/specs/2026-12-05-s7-ai-studio-point-control-themes.md`

## Global Constraints

- Base: current `main` release `v1.5.0`; intended product release is `v1.6.0`.
- SQLite unified database specification remains `v1.6.0`; do not alter schema, migrations, archive behavior, or timestamp semantics.
- No new third-party dependencies.
- Do not change S7 transport, protocol driver, address resolution, or write encoding.
- Write remains disabled by default; explicit opt-in and a second confirmation are mandatory.
- Do not automatically retry an UNKNOWN write.
- Keep existing single-click selection, polling, reconnect, and main-workspace controls.
- Do not publish a formal release until all automated and package-verification gates pass.

## Review Focus

- A filtered or refreshed result row must never resolve to a different point; test row-to-snapshot mapping after search and quality filtering.
- Header, blank-area, different-cell, and slow repeated clicks must not open the point dialog; test all double-click boundaries.
- A stale point or connection generation must not write; test quality changes, reconnects, and selection changes between opening and confirming.
- Cancellation and UNKNOWN write outcomes must not issue an automatic second write; test cancel and confirmed simulator write/readback.
- Every theme's light/dark semantic colors must remain readable and old preferences must migrate without losing platform fonts; test all palettes and legacy values.

---

### Task 1: Reliable result-table double-click detection

**Files:**
- Create: `internal/ui/result_table.go`
- Create: `internal/ui/result_table_test.go`
- Modify: `internal/ui/desktop.go` — change the result-table field to the wrapper type.
- Modify: `internal/ui/points.go` — construct the wrapper and connect the selected visible row to the existing result selection.

**Interfaces:**
- `pointClickTracker.mouseDown(position fyne.Position, now time.Time) (row int, double bool)`
- `pointClickTracker.selectRow(row int)`
- `resultTable` embeds `*widget.Table`, tracks the selected visible row, and exposes `onDoubleClick func(visibleRow int)`.
- `(*resultTable).MouseDown(event *desktop.MouseEvent)` delegates native table behavior and invokes the callback only for a same-position second click within 450 ms and 5 Fyne units.
- The first click in a sequence clears the existing table selection before the native table tap so repeated clicks on an already-selected cell still produce a fresh selection callback. The second click does not clear selection.

- [x] **Step 1: Write failing tracker tests**
  - `TestPointClickTrackerRecognizesSamePositionDoubleClick`: first click is not a double; after `selectRow(2)`, a second click at the same position at +300 ms returns row 2 and `double=true`.
  - `TestPointClickTrackerRejectsDifferentPosition`: a second click more than 5 units away is not a double.
  - `TestPointClickTrackerRejectsExpiredClick`: a second click at +451 ms is not a double.
  - `TestPointClickTrackerDoesNotReuseRowAfterNonDataClick`: no selected data row means no callback.
  - `TestResultTableIgnoresHeaderAndBlankAreaDoubleClick`: header and blank-area clicks never invoke the point callback.
  - `TestDoubleClickUsesFilteredSnapshotIndex`: a visible row after search/quality filtering opens the point at its mapped snapshot index, not the visible row number.

- [x] **Step 2: Run the focused tests and verify they fail**
  - Run: `go test -tags ci ./internal/ui -run 'TestPointClickTracker' -count=1`
  - Expected: FAIL because the tracker does not exist.

- [x] **Step 3: Implement the tracker and `resultTable` wrapper**
  - Use `time.Time` only for the click interval; keep the tracker deterministic by passing `now` into `mouseDown`.
  - Delegate table mouse handling to the embedded Fyne table.
  - Preserve existing `OnSelected` and `OnUnselected` callbacks; record the visible row only after a data-cell selection.
  - Invoke `onDoubleClick` with the visible row index; do not infer a point from a stale raw index.

- [x] **Step 4: Wire the wrapper into the points panel**
  - Keep the existing column order, sizing, filtering, and single-click behavior.
  - Resolve `visibleRow -> visibleResultRows[visibleRow] -> snapshot.Results[index]` before opening the dialog.
  - Ignore stale/out-of-range mappings.

- [x] **Step 5: Run focused tests**
  - Run: `go test -tags ci ./internal/ui -run 'TestPointClickTracker|TestResultTableIgnoresHeaderAndBlankAreaDoubleClick|TestDoubleClickUsesFilteredSnapshotIndex|TestFilteredResultSelectionUsesOriginalIndex' -count=1`
  - Expected: PASS; existing selection/filter tests remain unchanged in behavior.

- [x] **Step 6: Commit**
  - Commit message: `feat(ui): detect point result double-clicks`.

### Task 2: Independent point-control dialog with write safety

**Files:**
- Create: `internal/ui/point_control_dialog.go`
- Create: `internal/ui/point_control_dialog_test.go`
- Modify: `internal/ui/desktop.go` — add a completion-aware run helper while keeping `run(fn)` compatible.
- Modify: `internal/ui/points.go` — keep the existing main-panel write path intact and share only controller-level preview/verification behavior.

**Interfaces:**
- `(*Desktop).showPointControlDialog()` opens a modal “点位控制” dialog for the currently selected result.
- `(*Desktop).confirmPointWrite(point service.Point, value string, generation uint64, allowWrite bool, status *widget.Label)` performs fresh eligibility checks, previews the write, and opens a second confirmation.
- `(*Desktop).runWithCompletion(fn func(context.Context) error, done func(error))` performs the existing asynchronous work lifecycle and invokes `done` on the Fyne UI thread after refreshing the snapshot; `run(fn)` delegates to it with no callback.
- The dialog displays point name/address/type/count/quality/time/current value, target-value input, explicit allow-write checkbox, BOOL shortcuts, disabled reason, and execution/readback status.

- [ ] **Step 1: Write failing eligibility and cancellation tests**
  - `TestPointControlDialogDisablesWriteWhenDisconnected`: the dialog cannot authorize a write when the controller is disconnected.
  - `TestPointControlDialogDisablesWriteForBadQuality`: BAD and UNKNOWN point quality cannot authorize a write.
  - `TestPointControlWriteCancelDoesNotWrite`: after preview and dismissing the second confirmation, `Snapshot().WriteResult` remains nil.
  - `TestPointControlWriteConfirmationVerifiesReadback`: with the simulator connected and a GOOD point selected, confirm a valid target and assert one confirmed write and `Readback == "一致"`.
  - `TestPointControlWriteRejectsStaleGeneration`: changing the connection generation after opening the dialog prevents confirmation.
  - `TestPointControlWriteRejectsQualityOrSelectionChange`: a changed quality/address after opening the dialog prevents confirmation and performs no write.
  - Re-run existing service tests `TestVerifyWriteUnknownNeverRetries` and `TestUnknownNeverRetries` to prove the reused controller path never repeats an UNKNOWN write.

- [ ] **Step 2: Run focused tests and verify they fail**
  - Run: `go test -tags ci ./internal/ui -run 'TestPointControl' -count=1`
  - Expected: FAIL because the dialog and safety path do not exist.

- [ ] **Step 3: Implement the dialog**
  - Capture the selected `device.ReadResult`, resolved `service.Point`, and connection generation when opening.
  - Label the current value as a recent sample, not a real-time guarantee.
  - Keep the target value empty and the allow-write checkbox unchecked by default.
  - Show a clear reason when disconnected, reconnecting, busy, or quality is not GOOD.
  - BOOL shortcuts set the target entry only; they do not authorize or execute a write.

- [ ] **Step 4: Implement the independent confirmation path**
  - Require explicit allow-write, connected state, idle controller, GOOD quality, unchanged point/address/generation, and a valid `PreviewWrite`.
  - Show target, logical and resolved address, type/count, recent value, target value, and encoded bytes before confirmation.
  - On confirmation, re-check all captured inputs and busy state; call `Controller.VerifyWrite(ctx, req, true)` exactly once through the existing worker lifecycle.
  - Display the final write/readback outcome in the dialog and main workspace. Never retry UNKNOWN.

- [ ] **Step 5: Run focused tests**
  - Run: `go test -race -tags ci ./internal/ui -run 'TestPointControl|TestControlFromSelectedResultKeepsReadAddresses|TestSelectedControlInvalidatedOnConnectionChange' -count=1`
  - Run: `go test -race -tags ci ./internal/service -run 'TestVerifyWriteUnknownNeverRetries|TestUnknownNeverRetries' -count=1`
  - Expected: PASS; cancellation performs no write, confirmed simulator write reads back correctly, and UNKNOWN writes are never repeated.

- [ ] **Step 6: Commit**
  - Commit message: `feat(ui): add guarded point control dialog`.

### Task 3: Ten soft themes with live switching and migration

**Files:**
- Modify: `internal/ui/appearance.go` — palette registry, stable IDs, theme application, and preference migration.
- Modify: `internal/ui/workspace_menu.go` — expose all theme choices under “视图 → 界面主题”.
- Modify: `internal/ui/appearance_test.go` — palette, contrast, persistence, and migration tests.
- Modify: `internal/ui/workspace_menu_test.go` — menu coverage and live-selection tests.

**Interfaces:**
- Stable palette IDs and labels: `cloud-gray/云雾灰`, `sea-salt-blue/海盐蓝`, `glacier-cyan/冰川青`, `mint-green/薄荷绿`, `sage-green/鼠尾草绿`, `cream-beige/奶油米`, `almond-warm/杏仁暖`, `sakura-pink/樱花粉`, `lavender-purple/薰衣草紫`, `deep-sea-night/深海夜色`.
- `normalizeAppearance(value string) string` returns “跟随系统” or a known stable palette ID; legacy “浅色” and “深色” migrate to “云雾灰” and “深海夜色”.
- Each palette supplies light and dark semantic color maps; the system option uses the platform variant.
- `appearanceControls` retains the selector and selected stable ID so menu checks and preference values remain synchronized.

- [ ] **Step 1: Write failing palette and migration tests**
  - `TestAppearanceSupportsTenSoftPalettes`: exactly ten stable IDs exist, each resolves to a palette and is selectable.
  - `TestAppearanceMigratesLegacyPreferences`: legacy “浅色” and “深色” are normalized and persisted as stable IDs.
  - `TestAllSoftThemePalettesMeetSemanticContrast`: all text/status foreground combinations meet the existing 4.5:1 threshold in both light and dark variants.
  - `TestAppearancePreservesPlatformThemeAndPreference`: all choices preserve the underlying platform font and persist the selection.
  - `TestWorkspaceMenuListsAllTenThemes`: every theme appears and selection updates the checked menu item.

- [ ] **Step 2: Run focused tests and verify they fail**
  - Run: `go test -tags ci ./internal/ui -run 'TestAppearance|TestAllSoftTheme|TestWorkspaceMenu' -count=1`
  - Expected: FAIL because only the existing system/light/dark choices are available.

- [ ] **Step 3: Implement the ten-palette registry**
  - Provide light and dark variants for each named palette.
  - Keep semantic status colors distinct and readable; vary surface tint, primary, focus, selection, hover, and menu accents without replacing the platform theme's fonts or icons.
  - Store stable IDs in `ui.appearance`; migrate existing Chinese values on load.

- [ ] **Step 4: Update the theme menu**
  - Keep theme selection in the low-frequency menu, not the high-frequency control surface.
  - Add “跟随系统” and all ten named palettes; update checked state immediately after selection.
  - Do not remove other menu actions.

- [ ] **Step 5: Run focused tests and UI snapshots**
  - Run: `go test -race -tags ci ./internal/ui -run 'TestAppearance|TestAllSoftTheme|TestWorkspaceMenu' -count=1`
  - Expected: PASS for all ten palettes, both variants, persistence, migration, menu state, and font preservation.
  - Extend the Windows snapshot test to capture all ten palettes for visual review.

- [ ] **Step 6: Commit**
  - Commit message: `feat(ui): add ten persistent soft themes`.

### Task 4: Full regression, release documentation, and automated release gates

**Files:**
- Modify: `README.md` — document double-click control and the ten themes.
- Create: `docs/releases/v1.6.0.md` — record product changes and SQLite specification compatibility.
- Modify: `cmd/s7-ai/main.go` — set product version to `1.6.0` after feature implementation and focused tests pass.
- Modify only if needed: `.github/workflows/test.yml` — retain Windows/macOS/Linux tests and ensure snapshots are uploaded.

**Interfaces:**
- No protocol or database API changes.
- Product release version: `v1.6.0`.
- SQLite unified database specification remains `v1.6.0`.
- The existing `.github/workflows/release-after-ci.yml` is the release authority: it publishes only when a successful `main` push test belongs to a commit whose subject starts with `release(v1.6.0)`, and it verifies exact tested Windows artifacts and checksums before creating the tag/release.

- [ ] **Step 1: Run repository-wide static analysis**
  - Run: `go vet -tags ci ./...`
  - Expected: PASS with no new diagnostics.

- [ ] **Step 2: Run repository-wide tests**
  - Run: `go test -race -tags ci -count=1 -timeout 15m ./...`
  - Expected: PASS on the supported local environment.

- [ ] **Step 3: Run the pull-request CI matrix**
  - Push the feature branch and verify the `test` workflow passes on Windows, macOS, and Ubuntu.
  - Open a pull request so the Windows 7 compatibility-package job runs.
  - Inspect uploaded Windows GUI screenshots for all ten themes and the point-control dialog.

- [ ] **Step 4: Prepare the release candidate**
  - After focused tests pass, set the product version to `1.6.0` and add `docs/releases/v1.6.0.md`.
  - Explicitly state that SQLite unified database specification `v1.6.0` is unchanged.
  - Re-run PR CI against the exact release-candidate tree; verify Windows x64 and Windows 7 x64 ZIP structure, executable architecture, manifest, and SHA-256.
  - Verify the Windows GUI starts and the simulator control path completes a confirmed write/readback. State clearly that simulator testing does not replace real PLC field acceptance.

- [ ] **Step 5: Merge and trigger the guarded release workflow**
  - Merge only after all pull-request checks and package artifacts pass.
  - On `main`, create the explicit release commit with subject `release(v1.6.0): publish verified build`. This triggers the main-branch test workflow.
  - Do not manually create a tag. The existing release workflow must validate the exact tested commit, matching package manifests, ZIP structure, and SHA-256 before it automatically creates `v1.6.0` and uploads the verified Windows packages.
  - If any check fails or is pending, do not create the release commit.

- [ ] **Step 6: Verify the published release**
  - Confirm GitHub Release `v1.6.0` points to the tested release commit and contains Windows x64, Windows 7 x64, and SHA-256 assets.
  - Confirm the release notes and package checksums match the CI artifacts.
  - Commit message for release preparation: `release(v1.6.0): publish verified build`.
