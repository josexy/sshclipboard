# SSHClipboard

SSHClipboard uploads what you copy on Windows to a Linux server over SSH, and
puts the remote path back on your clipboard so you can paste it straight into
your SSH session.

Take a screenshot with **Win+Shift+S**, and a moment later the clipboard holds
`/home/alice/clipboard/screenshot_20261112-153045.png`, ready to paste into a
terminal or hand to a command-line tool on the server that takes a file path.
Copied files work the same way. Text stays on your computer unless you ask for
it.

## Screenshots

The main window, in each theme:

| Light | Dark |
| ----- | ---- |
| ![The Activity page in the light theme](docs/images/app-light.png) | ![The Activity page in the dark theme](docs/images/app-dark.png) |

**Appearance** in Settings switches between Light, Dark, and System, which
follows Windows.

**Settings → General → Language** defaults to **System**. SSHClipboard uses
the first supported Windows display language, falling back to English.
Choose **English** or **简体中文** (Simplified Chinese) to override it.
The change takes effect immediately, including in the tray and new
notifications, and stays in effect after a restart.

## What it does

- **Watches the clipboard** for screenshots, images, copied files, and text.
  It ignores its own writes and content that password managers mark as
  private.
- **Decides with rules** what to upload and where. By default, images and
  files upload, while text and files of 100 MB or more are skipped.
- **Names files from templates**, such as `screenshot_{datetime}.{ext}`, made
  safe for Linux.
- **Uploads over SFTP** in the background: it creates missing folders, writes
  each file under a temporary name and renames it once complete, retries
  dropped connections, and never overwrites a file unless you choose to.
- **Copies the remote path back** to the clipboard, ready to paste.
- **Keeps a searchable history**. In Activity, use **Ctrl+F** to search.
  The last column lets you copy a remote path or retry a failed upload.
  Right-click a row for all actions, including **Upload anyway** on skipped
  entries. With a row selected, **Ctrl+C** copies an uploaded path.
  Double-click a text or image entry or press **Space** to preview it.
  Use **Up** and **Down** to browse.

To upload the clipboard even when a rule would skip it, click **Upload now**
in the window, choose **Upload clipboard now** in the tray, or press
**Ctrl+Alt+U** from any app.

## Install

SSHClipboard runs on Windows 11, on x64 and Arm PCs.

1. Download the build for your PC, `windows-amd64` (most PCs) or
   `windows-arm64` (Arm PCs such as Snapdragon laptops).
2. Run the installer, or unpack the folder and start `SSHClipboard.exe`. Keep
   `Sqlitecore.dll` next to the executable: it is the app's database engine.

To build it yourself, with Go 1.27:

```sh
go tool mygo build -platform windows/amd64,windows/arm64
```

The bundles are written to `build/windows-amd64/` and `build/windows-arm64/`.

## First server setup

1. Choose **Add server** on the first Activity screen or in **Servers**.
2. Enter a **name** (such as `dev-box`), the **host**, and your **username**.
   The port defaults to 22 and the remote folder to `~/clipboard`.
3. Choose how to sign in:
   - **Password**: type it. It is kept in the Windows Credential Manager.
   - **Private key**: choose the key file, and type its passphrase if it has
     one. OpenSSH and PEM keys work.
   - **SSH agent**: uses the Windows **OpenSSH Authentication Agent** service,
     which must be running (Services → *OpenSSH Authentication Agent* →
     Startup type *Automatic*, then Start).
4. If the server is only reachable through a proxy, set **Proxy** to
   **SOCKS5** and enter the proxy's host and port (such as `127.0.0.1` and
   `1080` for a tunnel opened with `ssh -D 1080 jump-host`). Add a username
   and password only if the proxy asks for them. The proxy resolves the
   server's host name, so names that only resolve behind it work.
5. **Save**, then **Test connection**. The first connection shows the
   server's host key fingerprint: compare it with the server's
   (`ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`) and choose **Trust**.
   Hosts you already trust in `%USERPROFILE%\.ssh\known_hosts` are recognized
   without asking.

The first server you add becomes the active one. Switch servers from the window
header or the tray menu.

## Rules and file names

- [Capture rules](docs/rules.md): what is uploaded or skipped, conditions, the
  evaluation order, and folder and template overrides.
- [File naming](docs/naming.md): the template tokens, date formats, safe names,
  and dated folders.

## Defaults

The table shows the English rule names. New installations name the two
rules in the system's matched language. Changing the display language
keeps existing names and history intact.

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
  screenshot and copied file that the rules allow is uploaded to the active
  server. Text is skipped by default because it often holds secrets. Use the
  clipboard icon next to **Upload now** to pause or resume monitoring.
  A green check means monitoring is on. A gray X means it is paused.
  You can also choose **Pause monitoring** in the tray or switch to **Manual**
  capture mode in Settings.
- **Password-manager content is never captured.** Content marked private by
  password managers (KeePass, 1Password, Bitwarden) is ignored. You can turn
  this off in Settings, but there is little reason to.
- **Credentials stay in Windows.** Passwords, key passphrases, and proxy
  passwords are kept in the Windows Credential Manager, never in the app's
  database or logs. If the Credential Manager is unavailable, the app asks for
  them and keeps them only until it quits.
- **Host keys are verified.** Unknown or changed server keys need your
  approval, so uploads can't silently go to an impostor.
- **Local data.** The database (`sshclipboard.db`) and the staging folder for
  captured images and text live in `%APPDATA%\SSHClipboard`. History keeps at
  most 1000 entries for 30 days by default, and deleting an entry deletes its
  staged file. Files on servers are never deleted by the app.

## Troubleshooting

- **"The SSH agent is unavailable"**: start the *OpenSSH Authentication Agent*
  service, or use a key file.
- **"Failed while connecting through the proxy"**: the SOCKS5 proxy is not
  running or not reachable, it refused the proxy username or password
  ("sign-in refused"), or it could not reach the server. Check the proxy's
  host and port, and that the server's host and port are right as the proxy
  sees them.
- **"The host key of … changed"**: the server's key differs from the trusted
  one. If you reinstalled the server, choose **Replace**; otherwise, find out
  why before you do.
- **"This hotkey is unavailable"**: another app holds that key combination.
  Choose another in Settings; the previous one keeps working.
- **"content too large"**: the clipboard held an image or text over 64 MB, such
  as an 8K screenshot. Save it as a file and copy the file instead.
- **The database could not be read**: the app moves the damaged file aside as
  `sshclipboard.db.corrupt-<time>`, starts with defaults, and says where it
  kept the old file.

For testing a release, see the [manual test checklist](docs/manual-test.md).

## License

SSHClipboard is licensed under the [MIT License](LICENSE).
The Lucide icons retain their [original licenses](internal/view/icons/LICENSE).
