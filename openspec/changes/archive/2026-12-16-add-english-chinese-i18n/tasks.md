# Tasks

## 1. English and Simplified Chinese catalogs

- [x] 1.1 Extend `locales/en.json` for language choices, default rule and profile copy names, composed accessibility labels and startup diagnostics. Add `locales/zh-Hans.json` covering the full source catalog, including Activity previews. Update `locales/doc.go`, run `go tool mygo generate` and confirm `go tool mygo i18n check -generated .` reports both languages without warnings.
- [x] 1.2 Add tests in `locales/catalog_test.go` for matching nonempty message keys and ICU argument names independent of ordering. Verify that a fixture dropping a key or the fingerprint argument fails the comparison and both real catalogs pass.
- [x] 1.3 Exercise `locales.In` in both languages for 0, 1 and 2 uploads, failed counts, quit prompts, dates, times, speeds, literal braces and copy-back tokens. Verify `go test ./locales` passes with the exact English and Chinese summary examples in the desktop spec.

## 2. Saved preferences and editable names

- [x] 2.1 Add the language key, allowed values and System default in `internal/store/settings.go`. Extend the defaults, repository and write-failure tests for fresh, missing and unsupported values, rejected writes and reopen. Verify `go test -v ./internal/store` runs those tests without a schema change.
- [x] 2.2 Document the language preference and fallback in the README and add Language to the Defaults table and `readme_test.go`. Verify `go test . -run TestReadme` passes.
- [x] 2.3 Pass localized first-run rule names into database seeding using the matched system language from the desktop. Keep the English default examples in the README and document when names are assigned. Test fresh and recovered databases, reopening under another language and a renamed rule with history. With a configured test server verify the same text, 100 MB file and screenshot decisions in both languages.
- [x] 2.4 Use catalog messages for the copy and numbered copy names in `DuplicateProfile`. Extend `TestDuplicateProfile` to verify unique names in both languages, preservation of the original name and unchanged credential handling.

## 3. Native views and language-independent state

- [x] 3.1 Replace translated values with stable values and `ui.SelectNamed` for authentication, proxy, conflicts, separators, rule actions, capture mode and notifications. Switch a mounted tester between languages and verify the saved values, visibility of conditional fields and absence of unintended commands.
- [x] 3.2 Bind composed labels, accessible names, tooltips and validation errors to the current language across the five pages. With `ui.Tester.SetLocale` verify both switch directions, a pending server edit, a rule editor, a naming error and unchanged template previews.
- [x] 3.3 Check the Activity table, filters, context menu, pagination, summary and preview during a locale change. Fix stale text and verify tests preserve the selected entry, search criteria, preview content and clipboard contents.
- [x] 3.4 Localize the host key, secret and quit prompts in place. Test both languages with pending prompts and verify that switching preserves fingerprints and draft input without submitting, dismissing or approving anything. Keep the existing tester checks for untracked reads, static effects and writes during construction clean.

## 4. Language selection and desktop updates

- [x] 4.1 Add the keyboard-accessible Language selector to Settings → General using the existing asynchronous `SetSetting` flow. Extend the real settings and keyboard tests and inject a save error through the fake controller. Verify all three choices, persistence, recovery of the previous value and the error in the previous language.
- [x] 4.2 Replace the English restriction in `main.go` with the preference handling in design decisions 2 and 3. Test system preference ordering, `zh-CN`, `zh-SG`, `en-US`, an unsupported language or script, explicit overrides and returning to System. Verify rapid choices converge on the last saved preference and ordinary state updates never reapply it.
- [x] 4.3 Apply the saved preference before the initial window and tray, including hidden launches. Use the system language for startup failures before settings load. Extend `TestFatalView` with the newer database case in both languages and verify the version details are preserved.
- [x] 4.4 Refresh the window title and cached tray on effective language changes. Extend `TestTrayTooltipAndMenu` to verify the tooltip changes with an identical tray model and menu actions, checked server and monitoring state remain correct.
- [x] 4.5 Format each notification in one language and share the translation of known failure reasons with Activity. Extend `TestNoticeText` for both languages and verify filenames, paths, server errors, notification policy and click behavior are preserved.
- [x] 4.6 Add Windows steps to `docs/manual-test.md` for system matching, both switch directions, restart, login, unchanged tray state, notifications and switching during upload. Check that each step has an observable expected result and covers both languages.

## 5. Integration checks

- [ ] 5.1 Run `CGO_ENABLED=0 go test ./...`, `go tool mygo vet .`, `gofmt -l .` and `go tool mygo i18n check -generated .`. Confirm tests and vet pass, formatting output is empty, and the generated catalog is current. Check the Linux race run with `go test -race ./...` in CI or on Linux.
- [ ] 5.2 On Windows 11 run the new checklist with a test profile. Verify both themes at 860 × 560 and 150% scaling for readable Chinese glyphs, unclipped controls and keyboard focus. Record the build and results, including the tray-only launch and an uninterrupted upload with unchanged remote path and copied text.

## Verification on 2026-12-16

SSHClipboard 0.2.0, MyGo 1.0.0-beta.13, Go 1.27.4, Windows 11 Pro 22631 x64.

- Windows passed the full suite with CGO disabled and SQLite tests required, a shuffled repeat, `go test -race ./...`, MyGo vet, gofmt and the generated catalog check for all 308 messages. Both Windows architectures built successfully. No Linux distribution was available for the Linux race run.
- The native UI tester rendered the five pages and preview in English and Simplified Chinese at 860 × 560 and 150% scale in both themes. The upload button and column headings fit after adjusting the layout. Tab, Enter and Escape retained the language selector's focus. Switching preserved drafts, the current filter, preview content and pending approvals.
- An isolated native Windows test build used a temporary database, a loopback SFTP server, an in-memory credential backend, a test clipboard and captured notification text. On a system preferring `zh-CN` then `en-US`, the hidden launch produced a Chinese tray tooltip and menu. A second hidden launch used the saved English choice. Returning to System restored Chinese. Tray labels changed with no change in monitoring state.
- During two transfers, switching in opposite directions produced one completed entry per transfer. Both remote files matched the fixture. Activity, the captured notification and the test clipboard all reported `/home/alice/clipboard/sample.txt`. The fixture held the transfer open during each switch.
- Live sign-out and login, changing the Windows display language, and clicking an actual Windows notification remain unverified. The checks used an isolated app session and left the user's Windows settings and clipboard unchanged.

## Verification handoff

The maintainer approved archiving with two checks pending.

- **5.1** The Linux job in `.github/workflows/ci.yml` runs `go test -race ./...`. Its result is pending.
- **5.2** The maintainer will complete the Windows 11 checks in `docs/manual-test.md`, items 23–27.
