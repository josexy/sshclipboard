# desktop-shell Specification

## Purpose
Provides the Windows desktop experience around clipboard uploading: a clean native window with light and dark themes, a tray presence that keeps the app out of the way, notifications, a global hotkey, and localizable text.

## Requirements

### Requirement: Main window layout
The main window SHALL have a sidebar with Activity, Servers, Rules, Naming, and Settings. A header SHALL show the active server selector, the connection status, a monitoring on/off switch, and an "Upload clipboard now" button. The window SHALL reopen at its last size and position.

#### Scenario: Navigate to Rules
- **WHEN** the user selects Rules in the sidebar
- **THEN** the content area shows the rule list, and the header stays visible

#### Scenario: Window position remembered
- **WHEN** the user moves and resizes the window and restarts the app
- **THEN** the window opens at the same size and position

### Requirement: Appearance setting
Settings SHALL offer the appearance options System (the default), Light, and Dark. A change SHALL apply immediately to every open window and persist across restarts. In System mode, the app SHALL follow the OS light/dark setting as it changes.

#### Scenario: Switch to dark
- **WHEN** the user selects Dark
- **THEN** the window redraws in the dark theme without a restart, and the app starts in dark after a restart

#### Scenario: Follow the OS
- **WHEN** appearance is System and the user switches Windows to dark mode
- **THEN** the app switches to the dark theme within one second

### Requirement: Warm-neutral visual style
Both themes SHALL use a warm-neutral palette with a terracotta accent, similar to Claude's interface: a warm off-white background in light mode, a warm charcoal background in dark mode, and the same terracotta for primary actions, selection, and focus. Body text SHALL have a contrast ratio of at least 4.5:1 against its background in both themes.

#### Scenario: Contrast check
- **WHEN** the theme's text and background colors are measured in light and in dark mode
- **THEN** each pair has a contrast ratio of at least 4.5:1, and so does muted text against the background

#### Scenario: Primary action color
- **WHEN** the Servers view shows its "Add server" primary button
- **THEN** the button is filled with the terracotta accent in both themes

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

### Requirement: Tray icon and menu
The system SHALL show a tray icon whose image reflects the state (monitoring, paused, uploading, error). Its tooltip SHALL name the app, the active profile, and the state. Its menu SHALL contain Pause or Resume monitoring, Upload clipboard now, a Servers submenu that marks the active profile, Open SSHClipboard, and Quit. Clicking the icon SHALL show and focus the main window.

#### Scenario: Pause from the tray
- **WHEN** the user selects Pause monitoring in the tray menu
- **THEN** monitoring stops, the icon changes to the paused image, the menu item now reads Resume monitoring, and the window header switch is off

#### Scenario: Error state
- **WHEN** the most recent upload failed
- **THEN** the tray icon shows the error image until the next successful upload or until the user opens the Activity view

### Requirement: Close to tray
When "Close to tray" is on (the default), closing the main window SHALL hide it while monitoring and uploads continue. The first time this happens, a notification SHALL say the app is still running in the tray. Quit from the tray menu or Alt+F4 with the setting off SHALL exit the app.

#### Scenario: Close keeps running
- **WHEN** "Close to tray" is on, the user closes the window, and then copies a screenshot
- **THEN** the window is hidden, and the screenshot is still captured and uploaded

#### Scenario: Quit with uploads in progress
- **WHEN** the user selects Quit while an upload is in progress
- **THEN** the app asks whether to quit anyway, and when the user confirms, it exits and records the unfinished entries as interrupted on the next start

### Requirement: Start at login
Settings SHALL offer "Start at login" (off by default). When the app starts because of login, it SHALL start hidden in the tray with monitoring in its last saved state.

#### Scenario: Login start
- **WHEN** "Start at login" is on and the user signs in to Windows
- **THEN** the app starts with only the tray icon visible, and monitoring is on if it was on before

### Requirement: Single instance
Only one instance SHALL run per Windows user. Launching the app again SHALL show and focus the existing main window instead of starting a second process.

#### Scenario: Launch twice
- **WHEN** the app is running in the tray and the user starts it again from the Start menu
- **THEN** the existing window is shown and focused, and no second tray icon appears

### Requirement: Notifications
Settings SHALL offer notifications: All, Errors only (the default), or Off. In All, a successful upload notifies with the remote path. In All and Errors only, a failure notifies with the error. Clicking a notification SHALL open the Activity view.

#### Scenario: Error notification
- **WHEN** notifications are Errors only and an upload fails with "connection refused"
- **THEN** a Windows notification shows the file name and "connection refused", and clicking it opens Activity

#### Scenario: Notifications off
- **WHEN** notifications are Off and an upload fails
- **THEN** no notification appears, and the failure still shows in Activity and the tray icon

### Requirement: Global hotkey
Settings SHALL let the user set or disable a system-wide hotkey for "Upload clipboard now" (default Ctrl+Alt+U). If the hotkey can't be registered because another app holds it, the system SHALL show an error and keep the previous working hotkey.

#### Scenario: Hotkey from another app
- **WHEN** the user presses Ctrl+Alt+U while another application has focus and the clipboard holds a screenshot
- **THEN** the screenshot is captured with a manual trigger and uploaded

#### Scenario: Hotkey taken
- **WHEN** the user sets a hotkey that another application has already registered
- **THEN** an error says the hotkey is unavailable, and the previous hotkey stays active

### Requirement: Keyboard operable
Every control in the main window SHALL be reachable and usable with the keyboard alone, with a visible focus indicator.

#### Scenario: Keyboard only
- **WHEN** the user moves through the Servers view with Tab and Shift+Tab and presses Enter or Space
- **THEN** every button, field, and switch receives focus in order, shows a focus ring, and can be activated
