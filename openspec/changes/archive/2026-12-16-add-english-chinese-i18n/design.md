# Design

## Context

See [the proposal](proposal.md) for motivation and [the desktop scenarios](specs/desktop-shell/spec.md) for the language contract. The current `desktop-shell` specification requires English everywhere. The app enforces that with `App.SetLanguages("en")` in `main.go`. MyGo 1.0.0-beta.13 already registers the generated catalog, whose 288 English messages include the Activity preview.

Three details affect a live switch. Several editors keep translated labels as values. The tray skips updates when its model compares equal. First-run rule names and profile copy suffixes are English strings written into user data.

## Goals / Non-Goals

**Goals**

Use one saved preference, one effective language across native surfaces and repeatable tests independent of the developer's Windows language. Keep saves on the controller loop and presentation on the UI thread.

**Non-Goals**

Keep the current date and time formatting facilities, filename grammar, copy-back templates and diagnostic sources. No translation service, separate region preference, language packs or translation of user data.

## Decisions

### 1. Use MyGo's two registered catalogs

Keep `mygo.json` pointing at English. Add `locales/zh-Hans.json` with matching `@@locale`, extend `en.json` for new messages and run `go tool mygo generate`. The generated code embeds both catalogs and links the framework's Simplified Chinese strings. A parallel dictionary would bypass typed arguments, native language tracking and ICU plural handling.

Use whole messages for composed labels and accessible actions. Preserve ICU argument names, allow reordering, and use Chinese `other` forms with exact zero cases where meaningful. Keep quoted literal tokens such as `'{path}'` distinct from message arguments. Test key equality and nonempty values excluding metadata, and compare argument names with `i18n.ParseMessage` and `Args()`. The CLI warns on omissions, so exit status alone cannot guarantee coverage.

### 2. Keep the preference in SQLite

Add `language` to `store.Settings`, its key and `DefaultSettings`. Accept only the following values on write. On load use `system` for missing or unsupported choices. Do not persist the result of system matching.

| Stored preference | Settings label | Allowed languages at runtime |
| --- | --- | --- |
| `system` | System / 跟随系统 | `en`, `zh-Hans` in catalog order |
| `en` | English | `en` |
| `zh-Hans` | 简体中文 | `zh-Hans` |

Use the existing asynchronous `SetSetting` command and `setting` helper. Publish the committed preference through the immutable snapshot. On failure keep the previous setting and restore the control with its error. Syncing labels must never submit another command.

MyGo's `App.SetLocale` writes a separate file on Windows and applies a choice even if that write fails. That conflicts with the single database and durable save requirements. Instead, confine `App.SetLanguages` to the desktop wiring. Give it the explicit tag for a fixed choice and clear the restriction with `App.SetLanguages()` for System. Build the selector from stable choices, since `App.Languages()` reflects that restriction.

### 3. Apply the preference once per change

Remove the startup English restriction. On a fresh installation or when the database cannot be read, the registered catalogs allow system matching. MyGo matches OS preferences in order, including `zh`, `zh-CN` and `zh-SG` for Simplified Chinese. A Traditional Chinese preference alone falls back to English. A prefix check would ignore script and preference order.

Apply loaded settings before `App.Run`, including hidden launches. In the existing `Window.Update` path in `main.go`, compare the latest committed preference with the last applied preference before `app.Sync()`. Update the restriction only on a change. This also records an explicit choice when the displayed text happens to stay the same. Leave system change detection to MyGo.

Subscribe to `App.OnLocaleChanged` on the main thread. Refresh the window title and invalidate the tray's cached presentation even when `TrayModel.Equal` holds. Reuse the existing Windows right-click builder and refresh installed menus on other platforms. Format each new notification with one `locales.In(...)` value so a concurrent switch cannot mix title and body. Already delivered notifications stay in their original language.

### 4. Separate option values from their labels

Use `ui.SelectNamed` with stable values for language, capture mode, notification policy, authentication, proxy, conflict policy, separator and rule actions. Keep existing index-based controls where appropriate. Comparing a saved English label to a Chinese label can turn a private key into password authentication or a skip into an upload.

Use generated messages directly for simple text. Bind composed text, validation results and accessible descriptions to the locale using functions or memos. Keep error kinds and parameters until display. MyGo's `ui/language.go` can rebuild a view after an unbound language read in its body. Avoid such reads and any manual whole-window rebuild. Keep the same drafts, focus, history selection, preview and pending prompts throughout a switch. Translate known failure reasons consistently in Activity and notifications, and pass through external details unchanged. Use the structured schema versions for the startup warning.

### 5. Localize editable names only at creation

At startup match `App.PreferredLanguages()` against `locales.Catalog.Languages()` for the two seed names, using English on no match. Supply the names to the store's existing seed callback, keeping the source-language defaults for deterministic callers. The callback runs only for a new database, including recovery. For `DuplicateProfile`, format the copy and numbered copy from one catalog selection per command and retain the case-insensitive uniqueness check. An existing name can equal a shipped default by coincidence. Rewriting names by text would also change historical references and potentially change paths containing `{profile}`.

## Risks / Trade-offs

- **Stale labels or lost edits** → Exercise both directions with `ui.Tester.SetLocale` on a mounted view, including an open rule editor, a pending trust prompt and validation errors. Assert saved values and controller calls.
- **Language races** → Test a failed save and successive choices. Only the latest committed snapshot drives the desktop. Keep locale-sensitive tests isolated and reset tester state.
- **Clipping and font fallback** → Check headings, buttons, menus, table columns and dialogs in both themes at the minimum window size and at 150% Windows scaling.
- **System notifications vary by OS** → React when MyGo reports new display preferences and re-evaluate them on launch. Windows controls when it reports a system change.

## Migration Plan

Ship the catalogs, generated accessors and settings support together. Older databases use the existing missing-key defaults without a schema migration or a rewrite of rules and history. A rollback to the English-only binary ignores the extra key and continues to read saved names, including Chinese text.
