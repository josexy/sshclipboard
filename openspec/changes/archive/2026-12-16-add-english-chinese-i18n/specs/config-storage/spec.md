# Spec Delta

## MODIFIED Requirements

### Requirement: First-run defaults
When no database exists, the system SHALL create one with monitoring on, automatic capture mode, theme and display language set to System, default naming templates, the default rules and default action, notifications for errors only, retention of 1000 entries and 30 days, and no profiles.

#### Scenario: Fresh start
- **WHEN** the app starts for the first time on a system that prefers English
- **THEN** the database is created with the language set to System, the Servers view asks the user to add a server, and the Rules view lists "Skip text" and "Skip large files"

#### Scenario: First launch in Simplified Chinese
- **WHEN** the app starts for the first time on a system that prefers Simplified Chinese
- **THEN** the database stores System as the language preference, the Servers view asks in Chinese to add a server, and the Rules view lists "跳过文本" and "跳过大文件"

## ADDED Requirements

### Requirement: Persistent display language
The app SHALL store the selected language preference in the same per-user database as the other settings and use it before showing any window or tray text on subsequent launches. A missing or unrecognized preference SHALL behave as System and leave existing settings, rules, profiles and history intact.

#### Scenario: Upgrade from the English-only version
- **WHEN** a user with Simplified Chinese Windows opens an existing database without a language setting
- **THEN** the app opens in Simplified Chinese with 跟随系统 selected and all saved names, settings and history preserved

#### Scenario: Hidden launch after an explicit selection
- **WHEN** the user saves 简体中文 on English Windows and the app next starts hidden at login
- **THEN** the first tray tooltip, menu, new notification and reopened window use Simplified Chinese, and Settings shows 简体中文

#### Scenario: Remember System across restarts
- **WHEN** the user changes from English to System, quits and restarts after switching Windows to Simplified Chinese
- **THEN** the app opens in Simplified Chinese with 跟随系统 selected

#### Scenario: Language value from an unsupported release
- **WHEN** the saved language preference is `fr` on an English system
- **THEN** the app opens normally in English with System selected and lets the user save a supported preference
