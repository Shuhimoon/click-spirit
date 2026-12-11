# 薄荷綠柔和介面與程式整理 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把點擊精靈的 Flutter 介面換成薄荷綠、全圓角，手機版首頁只留步驟與固定的操作列，設定與腳本庫各成一頁，並刪掉不合理的程式。

**Architecture:** `_HomePageState` 保留所有狀態與處理函式；畫面元件拆成獨立檔案（狀態膠囊、操作列、設定頁、腳本庫頁、事件紀錄抽屜），由首頁傳入值與 callback。寬版（≥700）沿用雙欄，只換主題與操作列。

**Tech Stack:** Flutter 3.47.8（Material 3）、Dart、Go 1.26。

**Spec:** `docs/superpowers/specs/2026-12-11-soft-mint-ui-design.md`

## Global Constraints
- 主色 #4FA382、柔底 #DDF0E6、背景漸層 #F1F8F4 → #E2F1E9、卡片 #FCFEFD、文字 #2B463B、次要文字 #7C958A、錄製珊瑚紅 #E88B7D。
- 圓角：卡片 24（大卡片／對話框 28–32）、輸入框 18、按鈕膠囊（StadiumBorder）。
- 不改腳本 JSON 格式、Go 引擎、Kotlin。
- 不刪、不跳過任何既有測試；搬家的元件更新測試的找法，驗證的行為不變。
- `dart format --line-length 120`、`flutter analyze` 無問題、`go vet`、`go test ./...` 通過。

## Review Focus
- 手機小螢幕（360×640 dp）：「開始」仍不需捲動就看得到 → Task 4 測試用 360×640。
- 執行中：開始鍵變「停止」，按下會停止；錄製中錄製鍵變停止錄製 → Task 4 測試。
- 在設定頁改了欄位後返回，首頁按開始用的是新值 → Task 4 測試（改幾秒後開始為 0 再開始，不出現倒數）。
- 步驟很多（30 個）時清單可捲動、底部操作列不被擠掉 → Task 4 測試。
- 深色模式下文字仍可讀（label 顏色不是深色）→ Task 2 測試。

---

### Task 1: 刪掉沒在用的 TODOCapturer
**Files:** Modify `platform/capture.go`；Modify `platform/platform_test.go`
- [ ] 確認 `TODOCapturer`、`ErrCaptureNotImplemented` 除測試外無人使用（`grep -rn`）。
- [ ] 刪掉 `TODOCapturer` 型別與 `TestCaptureNotImplemented`；若 `ErrCaptureNotImplemented` 仍被其他平台檔用到則保留。
- [ ] `go vet ./... && go test ./...`、`GOOS=windows go vet ./...`、`GOOS=darwin CGO_ENABLED=0 go vet ./...` 通過。
- [ ] Commit。

### Task 2: 薄荷綠主題與柔和背景
**Files:** Modify `app/lib/ui/theme.dart`、`app/lib/ui/glass.dart`，以及所有用到 `ClickSpiritColors.systemBlue/systemRed/systemGreen/systemOrange` 的檔案；Test: `app/test/theme_test.dart`
**Produces:** `ClickSpiritColors.accent`（#4FA382）、`accentSoft`（#DDF0E6）、`danger`（#E07A6E）、`record`（#E88B7D）、`success`、`warning`；`ClickSpiritRadius.card = 24`、`.field = 18`、`.dialog = 32`。
- [ ] 寫 `theme_test.dart`：`ClickSpiritTheme.light().colorScheme.primary == Color(0xFF4FA382)`；淺色 `textTheme.bodyMedium!.color == Color(0xFF2B463B)`；深色 bodyMedium 顏色亮度 > 0.7；`GlassBackground` 子樹沒有 `ImageFiltered`；`GlassButton` 用 StadiumBorder（找 `Material` 的 shape）。
- [ ] 跑測試確認失敗。
- [ ] 改 palette、ColorScheme、文字顏色、元件主題（按鈕膠囊、輸入框 18、對話框 32、Switch、SegmentedButton、Tooltip 12）；`systemBlue`→`accent` 等全域改名；背景改成兩色漸層＋兩個不模糊的淡色大圓（RadialGradient），移除 `ImageFilter.blur`。
- [ ] 測試通過、`flutter analyze` 乾淨、全部測試通過。
- [ ] Commit。

### Task 3: 步驟列改成「⋮」選單、長按拖曳、兩行不截字
**Files:** Modify `app/lib/ui/step_list.dart`；Modify `app/test/editor_test.dart`、`app/test/step_tile_test.dart`
**Produces:** `StepList` 拿掉 `onSelect`（點整列改成呼叫 `onEdit(index)`）；每列 `PopupMenuButton` key `step-menu-$index`，項目「編輯」「複製」「刪除」。保留 key：`step-tile-$i`、`step-title-$i`（文字仍為「步驟 N」）、`step-summary-$i`（地點與按鍵，最多 2 行）、`drag-$i`（桌機拖曳把手）；整列另包 `ReorderableDelayedDragStartListener` 讓手機長按拖曳。
- [ ] 改 `editor_test` 的複製：點 `step-menu-0` → 點「複製」；新增測試：點 `step-tile-0` 開出編輯對話框；`step-summary-0` 的 `maxLines == 2`；`step_tile_test` 移除 `onSelect`。
- [ ] 跑測試確認失敗。
- [ ] 實作上述版面；執行中那列用主色外框與「第 N/M 次」小膠囊。
- [ ] 全部測試通過、analyze 乾淨。
- [ ] Commit。

### Task 4: 手機版首頁、操作列、設定頁、腳本庫頁、事件紀錄
**Files:** Create `app/lib/ui/home/status_pill.dart`、`app/lib/ui/home/action_bar.dart`、`app/lib/ui/settings_page.dart`、`app/lib/ui/library_page.dart`、`app/lib/ui/log_sheet.dart`；Modify `app/lib/ui/home_page.dart`；Test: `app/test/phone_layout_test.dart`
**Interfaces (Produces):**
- `StatusPill({required String status, required Color color, bool? a11y, VoidCallback? onOpenA11y})`，key `status-text` 給狀態文字。
- `ActionBar({required bool running, required bool recording, required bool busy, required VoidCallback onStart, required VoidCallback onStop, required VoidCallback onToggleRecord, required VoidCallback onMore})`；按鈕 key：`action-start`（running 時文字「停止」）、`action-record`、`action-more`。
- `SettingsPage`（`Navigator.push`）：收 home 的 TextEditingController 們、`showHotkey`、顯示點擊與小浮窗的值與 callback、`backend`、`onOpenA11y`。欄位沿用 key `start-delay`、`show-clicks-switch`、`show-bubble-switch`。
- `LibraryPage`：收 `ScriptLibrary`、`String defaultId`、callbacks `onOpen(LibraryEntry)`、`onSetDefault`、`onDelete`、`Future<void> Function() onSaveCurrent`、`onOpenFile`、`onSaveFile`；動作後自行 `library.list()` 重新整理；沿用 key `library-save`。
- `showLogSheet(BuildContext, List<EngineEvent>)`。
- [ ] 寫 `phone_layout_test.dart`（360×640 dp 與 412×915 dp）：`action-start` 在畫面內且不需捲動（`tester.getRect` 在 view 內）；點 tooltip「設定」→ 出現 `start-delay`；把它改成 0、返回、按開始 → engine 收到的 script `startDelaySec == 0`；點 tooltip「腳本庫」→ 出現 `library-save`，按下後 library 有 1 筆；開始後 `action-start` 文字是「停止」且按下呼叫 `engine.stop`；`action-more` 開出含「錄影轉腳本」「事件紀錄」的選單；30 個步驟時 `action-start` 仍在畫面內。
- [ ] 跑測試確認失敗。
- [ ] 實作窄版版面：標題列（腳本名稱小字＋「點擊精靈」＋腳本庫／設定圓鈕）、StatusPill、步驟標題列（步驟數＋「長按可拖曳排序」）、StepList（Expanded）、清單尾「＋ 新增步驟」、ActionBar；倒數卡沿用 key。Android（`enableAccessibility`）不顯示熱鍵欄位、停止與緊急停止合一。
- [ ] 寬版：設定欄位、開關、腳本庫卡保留在左欄（既有測試靠它）；操作列換新樣式並合併錄製鍵（開始錄製／停止錄製 → 一顆，文字依狀態）；Wayland 說明只在 `_backend` 含 `uinput` 時顯示。
- [ ] 全部測試通過、analyze 乾淨、`dart format` 無變更。
- [ ] 截圖（`app/test/_shots`，不提交）檢查手機淺色、深色與寬版。
- [ ] Commit。

### Task 5: 收尾
- [ ] README 介面段落更新（設定頁、腳本庫頁的位置）。
- [ ] `go test -race ./...`、`flutter analyze`、`flutter test` 全過；推分支、等 CI 六項綠；更新 PR #1 說明（加「第二輪」段落與截圖說明）。
