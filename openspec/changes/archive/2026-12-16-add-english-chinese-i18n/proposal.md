# Proposal

## Why

SSHClipboard forces English even on a Chinese Windows desktop. Users need to understand upload failures, clipboard settings and host key warnings in their preferred language without restarting a running upload.

## What Changes

- Ship English and Simplified Chinese for the five pages, Activity previews, dialogs, validation messages, accessible labels, tray and notifications. Keep English as the fallback when no supported language matches.
- Follow the system's preferred display languages by default, including for people upgrading from the English-only release. Offer **System / 跟随系统**, **English** and **简体中文** under Settings → General. Apply a saved choice immediately and remember it through restarts and login launches.
- Keep drafts, selected options, filters and running uploads intact during a switch. Translate the explanations around paths, names, fingerprints and external diagnostics while preserving those values exactly.
- Give the two default rules and newly duplicated profiles localized names when created. Existing names and recorded history stay as saved.
- Check that both catalogs cover the same messages and retain their arguments. Keep file naming tokens and copied command text independent of the display language.

## Capabilities

### New Capabilities

None.

### Modified Capabilities

- `desktop-shell` replaces the English-only requirement with bilingual text, language selection, live updates and preservation of user data.
- `config-storage` adds System as the default language preference and defines the behavior for older databases.
- `capture-rules` specifies the first-run rule names in each language while keeping their order, conditions and actions.

## Impact

The change uses MyGo's existing catalogs, the SQLite settings table and the current controller command for settings. It affects `locales/`, `main.go`, `desktop.go`, `internal/view`, `internal/store`, `internal/core`, their tests, the README defaults and the Windows checklist. It needs no schema migration or new dependency.

The scope is the desktop app. Additional translations, document translation, changes to system-owned dialogs and changes to capture, SSH, SFTP or clipboard behavior are outside this proposal.
