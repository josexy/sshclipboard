# config-storage Specification

## Purpose
Persists the app's configuration and history in a local SQLite database, so settings survive restarts and upgrades, and recovers safely when the database is missing, outdated, or damaged.

## Requirements

### Requirement: Single local database
The system SHALL store all configuration and history in one SQLite database file, `sshclipboard.db`, in the app's per-user data folder. This covers settings, profiles without secrets, rules, naming templates, trusted host keys, daily counters, and history.

#### Scenario: Database location
- **WHEN** the app runs for Windows user `alice`
- **THEN** its configuration is in `sshclipboard.db` under alice's app data folder for SSHClipboard, and other Windows users don't see it

### Requirement: Durable saves
The system SHALL persist each committed configuration change (a saved form or a toggled setting) before confirming it in the UI. A change that cannot be persisted SHALL show an error and leave the previous value in effect.

#### Scenario: Survives a crash
- **WHEN** the user turns on "Start at login" and the process is killed a moment later
- **THEN** "Start at login" is still on after the next start

#### Scenario: Write fails
- **WHEN** saving a rule fails because the disk is full
- **THEN** the UI shows the error, and the rule list is unchanged

### Requirement: First-run defaults
When no database exists, the system SHALL create one with monitoring on, automatic capture mode, theme and display language set to System, default naming templates, the default rules and default action, notifications for errors only, retention of 1000 entries and 30 days, and no profiles.

#### Scenario: Fresh start
- **WHEN** the app starts for the first time on a system that prefers English
- **THEN** the database is created with the language set to System, the Servers view asks the user to add a server, and the Rules view lists "Skip text" and "Skip large files"

#### Scenario: First launch in Simplified Chinese
- **WHEN** the app starts for the first time on a system that prefers Simplified Chinese
- **THEN** the database stores System as the language preference, the Servers view asks in Chinese to add a server, and the Rules view lists "跳过文本" and "跳过大文件"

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

### Requirement: Versioned schema migrations
The database SHALL record its schema version. On startup, the system SHALL apply each pending migration in order, each one atomically. If a migration fails, the database SHALL stay at its previous version, and the app SHALL show the error instead of running with a partial schema.

#### Scenario: Upgrade from an older version
- **WHEN** an app with schema version 3 opens a database at version 1
- **THEN** migrations 2 and 3 are applied in order, and the database records version 3

#### Scenario: Database from a newer app
- **WHEN** the app with schema version 3 opens a database at version 5
- **THEN** the app does not modify the database, and it shows that the data was created by a newer version

### Requirement: Recovery from an unreadable database
If the database file cannot be opened or fails its integrity check, the system SHALL rename it to `sshclipboard.db.corrupt-<timestamp>`, create a new database with defaults, and tell the user where the old file was kept.

#### Scenario: Corrupt file
- **WHEN** `sshclipboard.db` contains random bytes at startup
- **THEN** it is renamed with a `.corrupt-` suffix, the app starts with defaults, and a message shows the renamed file's path

### Requirement: Secrets excluded
The database SHALL NOT contain passwords, passphrases, or private key material. Profiles store only the path of a private key file and a reference to their secret in the OS credential store.

#### Scenario: Inspect the database
- **WHEN** the database file is opened with any SQLite tool after profiles with passwords and key passphrases were saved
- **THEN** no column contains a password, a passphrase, or private key bytes

### Requirement: Staging folder location
The system SHALL keep staged image and text files in a staging folder, by default a `staging` folder inside the app's per-user data folder. The user can choose another folder in Settings. Existing staged files stay where they are, and new captures use the new folder.

#### Scenario: Change staging folder
- **WHEN** the user sets the staging folder to `D:\clip-staging`
- **THEN** the next image is staged in `D:\clip-staging`, and earlier history entries still open their files from the old location
