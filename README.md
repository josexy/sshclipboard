# SSHClipboard

SSHClipboard uploads what you copy on Windows to a Linux server over SSH,
and puts the remote path on your clipboard, ready to paste into your SSH
session.

Take a screenshot with **Win+Shift+S**, and a moment later the clipboard
holds `/home/alice/clipboard/screenshot_20261112-153045.png`. Copied files
work the same way. Text stays on your computer unless you upload it
yourself.

| Light | Dark |
| ----- | ---- |
| ![The Activity page in the light theme](docs/images/app-light.png) | ![The Activity page in the dark theme](docs/images/app-dark.png) |

## What it does

- **Watches the clipboard** for screenshots, images, copied files, and text.
  It ignores its own writes and content that password managers mark as
  private.
- **Decides with rules** what to upload and where. By default, images and
  files upload, while text and files of 100 MB or more are skipped.
- **Names files from templates**, such as `screenshot_{datetime}.{ext}`,
  made safe for Linux.
- **Uploads over SFTP** in the background. It creates missing folders,
  writes each file under a temporary name and renames it when complete,
  retries dropped connections, and never overwrites a file unless you
  choose to.
- **Copies the remote path back** to the clipboard.
- **Keeps a searchable history** in **Activity**. **Ctrl+F** searches, and
  **Ctrl+C** copies the selected row's remote path. **Space** or a
  double-click previews a text or image entry, and **Up** and **Down**
  browse. The last column copies a path or retries a failed upload; the
  right-click menu has every action, including **Upload anyway** for
  skipped entries.

To upload the clipboard even when a rule would skip it, click **Upload
now**, choose **Upload clipboard now** in the tray, or press **Ctrl+Alt+U**
in any app.

**Settings** sets the appearance (Light, Dark, or System) and the language
(English, 简体中文, or System, which uses the first supported Windows
display language and falls back to English). Changes apply at once,
including to the tray.

## Install

SSHClipboard runs on Windows 11, on x64 and Arm PCs.

1. Download the build for your PC from the GitHub releases page:
   `windows-amd64` for most PCs, or `windows-arm64` for Arm PCs such as
   Snapdragon laptops.
2. Run the installer, or unzip the portable build and start
   `SSHClipboard.exe`. Keep `Sqlitecore.dll`, the database engine, next to
   it.

## First server setup

1. Choose **Add server** on the Activity page or in **Servers**.
2. Enter a **name** (such as `dev-box`), the **host**, and your
   **username**. The port defaults to 22 and the remote folder to
   `~/clipboard`.
3. Choose how to sign in:
   - **Password**: kept in the Windows Credential Manager.
   - **Private key**: choose the key file (OpenSSH or PEM), and enter its
     passphrase if it has one.
   - **SSH agent**: uses the Windows *OpenSSH Authentication Agent*
     service, which must be running (in Services, set its startup type to
     *Automatic* and start it).
4. If the server is only reachable through a proxy, set **Proxy** to
   **SOCKS5** and enter its host and port (such as `127.0.0.1` and `1080`
   for `ssh -D 1080 jump-host`). Add a username and password only if the
   proxy asks for them. The proxy resolves the server's host name, so names
   that only resolve behind it work.
5. **Save**, then **Test connection**. On the first connection, compare the
   host key fingerprint with the server's
   (`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`) and choose
   **Trust**. Hosts already in `%USERPROFILE%\.ssh\known_hosts` are trusted
   without asking.

The first server you add becomes the active one. Switch servers in the
window header or the tray menu.

## Rules and file names

- [Capture rules](docs/rules.md): what is uploaded or skipped, and where.
- [File naming](docs/naming.md): template tokens, date formats, safe names,
  and dated folders.

## Defaults

Rule names are shown in English. A new installation names them in its
display language, and changing the language later keeps existing names.

| Setting | Default |
|---------|---------|
| Monitoring | On |
| Capture mode | Automatic |
| Hotkey for "Upload clipboard now" | Ctrl+Alt+U |
| Skip confidential content | On |
| Rules | "Skip text", then "Skip large files" (100 MB or more) |
| When no rule matches | Upload |
| Image file names | `screenshot_{datetime}.{ext}` |
| File names | `{name}.{ext}` |
| Text file names | `clip_{datetime}.{ext}` |
| Port | 22 |
| Proxy | No proxy |
| Proxy port | 1080 |
| Remote folder | `~/clipboard` |
| Create missing folders | On |
| If the file exists | Rename |
| Copy remote path after upload | On |
| Clipboard text | `{path}` |
| Shell-quote paths | On |
| Notifications | Errors only |
| Appearance | System |
| Language | System |
| Close to tray | On |
| Start at login | Off |
| History kept | 1000 entries, 30 days |

## Privacy

- **What you copy can leave your computer.** In automatic mode, every
  screenshot and copied file that the rules allow goes to the active
  server. Text is skipped by default because it often holds secrets. To
  stop, click the clipboard icon next to **Upload now** (a green check means
  monitoring, a gray X paused), choose **Pause monitoring** in the tray, or
  switch to **Manual** capture mode in Settings.
- **Password-manager content is never captured.** Content that password
  managers such as KeePass, 1Password, and Bitwarden mark as private is
  ignored. You can turn this off in Settings, but there is little reason
  to.
- **Credentials stay in Windows.** Passwords, key passphrases, and proxy
  passwords are kept in the Windows Credential Manager, never in the app's
  database or logs. If the Credential Manager is unavailable, the app asks
  for them and keeps them only until it quits.
- **Host keys are verified.** Unknown or changed server keys need your
  approval, so uploads can't silently go to an impostor.
- **Local data.** The database (`sshclipboard.db`) and the staged copies of
  captured images and text are in `%APPDATA%\SSHClipboard`. History keeps
  at most 1000 entries for 30 days by default, and deleting an entry
  deletes its staged copy. The app never deletes files on servers.

## Troubleshooting

- **"The SSH agent is unavailable"**: start the *OpenSSH Authentication
  Agent* service, or use a key file.
- **"Failed while connecting through the proxy"**: the SOCKS5 proxy is not
  running or reachable, refused the proxy username or password ("sign-in
  refused"), or could not reach the server. Check the proxy's host and
  port, and that the server's host and port are right as the proxy sees
  them.
- **"The host key of … changed"**: the server's key differs from the
  trusted one. If you reinstalled the server, choose **Replace**;
  otherwise, find out why first.
- **"This hotkey is unavailable"**: another app holds that key combination.
  Choose another in Settings; the previous one keeps working.
- **"content too large"**: the clipboard held an image or text over 64 MB,
  such as an 8K screenshot. Save it as a file and copy the file instead.
- **The database could not be read**: the app moves the damaged file aside
  as `sshclipboard.db.corrupt-<time>`, starts with defaults, and says where
  it kept the old file.

## Development

Build with Go 1.27:

```sh
go tool mygo build -platform windows/amd64,windows/arm64
```

This writes the apps to `build/windows-amd64/` and `build/windows-arm64/`.
[AGENTS.md](AGENTS.md) lists the test and release commands and the
project's rules, and the [manual test checklist](docs/manual-test.md) has
the checks that need a Windows desktop.

## License

SSHClipboard is licensed under the [MIT License](LICENSE). The Lucide icons
keep their [original licenses](internal/view/icons/LICENSE).
