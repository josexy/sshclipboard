# Spec Delta

## MODIFIED Requirements

### Requirement: Localizable text
The app SHALL ship complete English and Simplified Chinese message catalogs. All user-visible text supplied by the app SHALL come from the catalogs, including accessible labels, dialogs, previews, validation errors, tray text and notifications. Both languages SHALL preserve message arguments and use their own plural forms for counts. English SHALL be the fallback for an unavailable message.

#### Scenario: Non-English Windows
- **WHEN** the app follows the system and German is the only preferred Windows display language
- **THEN** all window, tray, and notification text is in English

#### Scenario: Plurals
- **WHEN** the English Activity summary shows 1 uploaded entry and then 2
- **THEN** it reads "1 file uploaded" and then "2 files uploaded"

#### Scenario: Chinese counts
- **WHEN** the Simplified Chinese Activity summary shows 0, 1 and then 2 uploads
- **THEN** it reads "已上传 0 个文件", "已上传 1 个文件" and "已上传 2 个文件" respectively

#### Scenario: Chinese desktop
- **WHEN** the user opens the app in Simplified Chinese and visits Activity, Servers, Rules, Naming and Settings
- **THEN** the navigation, header, page controls, preview help, context menus, tooltips and accessible names use Simplified Chinese
- **AND** the error for an invalid port and the confirmation to quit during an upload use Simplified Chinese

#### Scenario: Startup failure before settings can be read
- **WHEN** Windows prefers Simplified Chinese and the app cannot open a database from a newer version
- **THEN** the app explains the version problem in Simplified Chinese using the system preference and leaves the database untouched

## ADDED Requirements

### Requirement: Display language preference
Settings → General SHALL provide a keyboard-accessible language selector with System (跟随系统), English and 简体中文. The two explicit choices SHALL always appear in their own language. System SHALL use the first supported language in the OS display preference list and fall back to English when none matches. An explicit choice SHALL take precedence over OS preferences.

#### Scenario: Match a supported language
- **WHEN** the system preference list is `de-DE`, `zh-CN`, `en-US` and the preference is System
- **THEN** the app shows Simplified Chinese and the selector shows 跟随系统

#### Scenario: No supported script
- **WHEN** the system preference list contains only `zh-Hant-TW` and the preference is System
- **THEN** the app shows English and the user can still select 简体中文

#### Scenario: Explicit choice matches the current language
- **WHEN** the user selects English on an English system, then Windows changes to Simplified Chinese
- **THEN** the app stays in English, including after restart, and the selector shows English

#### Scenario: Return to System
- **WHEN** the user selects System on a Simplified Chinese desktop, then the OS reports English as the preferred display language
- **THEN** the app first switches to Simplified Chinese and then to English, with the selector still set to System

### Requirement: Live language changes
A successful language change SHALL update the visible interface and tray tooltip immediately without restarting. Menus opened and notifications issued after the change SHALL use the new language. If saving fails, the app SHALL retain the previous choice and language and display the error in that language.

#### Scenario: Switch while the tray state is unchanged
- **WHEN** the user selects 简体中文 in English Settings while monitoring is active for `dev-box`
- **THEN** Settings and the sidebar switch to Chinese and the tray tooltip shows the Chinese monitoring state with `dev-box`
- **AND** the next tray menu and upload notification are in Chinese, with the original file name and remote path

#### Scenario: Switch back by keyboard
- **WHEN** the user selects English by keyboard in Chinese Settings
- **THEN** the open page and tray tooltip return to English without leaving Settings or restarting

#### Scenario: Language save fails
- **WHEN** the current choice is English and saving 简体中文 fails
- **THEN** the selector returns to English, the window and tray remain in English and the user sees an error in English

### Requirement: Language-independent state and data
Changing the language SHALL preserve the current page, drafts, selected values, filters, pending approvals and running transfers. The app SHALL preserve names, paths, clipboard content, template syntax, fingerprints and external diagnostics verbatim. It SHALL localize only the app-supplied parts of new names at creation.

#### Scenario: Preserve a draft
- **WHEN** a user edits a server to use a private key, skip existing files and separate paths with new lines, changes language in Settings, then returns and saves the server
- **THEN** the saved profile uses those exact choices and retains the edited values

#### Scenario: An upload needs approval
- **WHEN** the display language changes while an upload awaits approval of a changed host key
- **THEN** the prompt shows the same old and new fingerprints with translated actions and the upload stays blocked pending explicit approval

#### Scenario: Preserve content during an upload
- **WHEN** the display language changes during an upload with an Activity search and filter in place
- **THEN** the search and filter remain, the same upload continues, and the resulting path and copied text follow the original templates

#### Scenario: Localized instructions and raw diagnostics
- **WHEN** the user reads template help and an upload failure in Simplified Chinese
- **THEN** the explanations use Chinese while tokens such as `{date:FORMAT}`, `{path}` and `{{` and a server's `connection refused` message remain literal

#### Scenario: Duplicate a profile
- **WHEN** the user duplicates `dev-box` twice in Simplified Chinese and switches to English
- **THEN** the two names retain `dev-box` and their distinct Chinese copy suffixes, and the original name stays unchanged
