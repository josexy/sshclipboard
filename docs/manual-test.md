# Manual test checklist

Run this on a **Windows 11** machine against a **Linux** server reachable over
SSH, with a build from `go tool mygo build -platform windows/amd64` (or
`windows/arm64` on an Arm PC). Use a separate test account with a fresh
database. The checklist uses the English control names.

The automated tests cover the logic behind every item (`go test ./...`); these
steps check what only a real desktop can: the Windows clipboard, the tray,
notifications, the global hotkey, login items, and a real OpenSSH server.

Record each result as **pass**, **fail** (with what happened), or **n/a**, with
the date and the build's version.

| Build | Windows version | Server | Tester | Date |
|-------|-----------------|--------|--------|------|
| | | | | |

## Setup

1. Start the app with no saved servers. **Activity** offers **Add server**.
   The upload button is disabled until a server is active.
2. Choose **Add server** and enter `dev-box`, the server's host and user, and
   a password. Leave the port at 22 and the folder at `~/clipboard`. Scroll
   to the bottom and choose **Save** in the fixed action bar.
   `dev-box` becomes the active server in the header.
3. **Test connection**: the first connection asks to verify the host key (see
   item 8), then reports `Connected. Uploads go to /home/<user>/clipboard`.

## Checklist

| # | Steps | Expected | Result |
|---|-------|----------|--------|
| 1 | Take a region screenshot with **Win+Shift+S**. | Within a second, Activity shows an image entry `screenshot_YYYYMMDD-HHmmss.png`, uploaded, with a thumbnail; the file is in `~/clipboard` on the server; the clipboard holds its absolute path. | |
| 2 | In File Explorer, select two files and a folder, and press **Ctrl+C**. | Both files upload; the folder is recorded as skipped, "folders are not supported". The clipboard holds both paths separated by a space. | |
| 3 | In a password manager (KeePass, 1Password, or Bitwarden), copy a password. | Nothing is captured or recorded. | |
| 4 | Copy several lines of CRLF text from a Windows editor. Choose **Upload anyway** on the skipped entry. | The "Skip text" rule prevents automatic upload. The manual upload produces a UTF-8 `clip_….txt` with LF line endings. Copying the path back creates no new entry. | |
| 5 | Copy a screenshot, then paste (**Ctrl+V**) into an SSH session to the server, e.g. after `ls -l `. | The pasted remote path names the uploaded file, and `ls` lists it. With a file name containing a space, the path is single-quoted. | |
| 6 | Choose **Pause monitoring** in the tray, copy a file, then hover over the clipboard icon beside **Upload now**. Click the icon to resume. | The tray shows two bars and offers **Resume monitoring**. The header shows a gray X with a resume hint, then a green check with a pause hint. The file stays uncaptured. | |
| 7 | With another application focused and a screenshot on the clipboard, press **Ctrl+Alt+U**. Then set the hotkey to one another app holds (e.g. **Ctrl+C**) in Settings. | The screenshot uploads with trigger "Manual". Setting a taken hotkey shows "This hotkey is unavailable…" and Ctrl+Alt+U keeps working. | |
| 8 | Host key, first use: before trusting `dev-box`, close the window to the tray and copy a screenshot. Then open the app. Change the server's host key (e.g. regenerate it) and copy again. | First use: a notification asks to verify the server, the upload waits, nothing is sent; opening the app shows the key type and SHA-256 fingerprint; **Trust** uploads it. Changed key: the upload fails with "host key changed", a warning shows the trusted and new fingerprints, and **Replace** then **Retry** uploads it. | |
| 9 | Reboot the server (or restart `sshd` and kill the session). After it is back, copy a screenshot. | The status shows the connection lost, then reconnects by itself and uploads; the status returns to Connected. | |
| 10 | Close the window (title bar ×). Copy a screenshot. | The window hides, the first time a notification says the app is still running, and the screenshot still uploads. Clicking the tray icon shows the window. | |
| 11 | With the app in the tray, start it again from the Start menu. | The existing window shows and takes the focus; no second tray icon appears. | |
| 12 | Settings → **Start at login** on. Sign out and in. | The app starts with only the tray icon; monitoring is in its last state. | |
| 13 | Settings → Appearance **Dark**, **Light**, then **System**, and switch Windows between light and dark mode. | The window redraws at once in each; in System it follows Windows within a second; after a restart it keeps the choice. In each, right-clicking an Activity entry shows an icon by every menu item, in the menu's text color. | |
| 14 | Start a large upload (a file of a few hundred MB) and choose **Quit** in the tray menu. | The app asks to quit while uploading; after **Quit** and a restart, the entry shows failed "interrupted" with **Retry**. | |
| 15 | Cancel a large upload from Activity while it is about 30% done. | It stops within a second, shows Cancelled, and no file (not even a `.part`) is left on the server. | |
| 16 | Move and resize the window, quit from the tray, and start again. | The window opens at the same size and position. | |
| 17 | Copy a very large bitmap (a full 8K or multi-monitor screenshot). | It is recorded as skipped, "content too large", with no staged file. | |
| 18 | Set notifications to **Errors only**, stop the server's SSH service, and copy a screenshot. Click the notification. | After the retries a notification names the file and "connection refused"; clicking it opens Activity; the tray shows the error badge until the next success or until Activity is opened. | |
| 19 | Open a SOCKS5 tunnel with `ssh -D 1080 jump-host`. Set `dev-box`'s proxy to **SOCKS5**, `127.0.0.1`, port `1080`, and its host to a name that only resolves behind the jump host. **Test connection**, then copy a screenshot. Stop the tunnel and copy again. | The test succeeds and the screenshot uploads through the tunnel. With the tunnel stopped, the test fails "while connecting through the proxy", and the upload fails with the proxy's error after the retries. | |
| 20 | Copy a 4K screenshot and a text of about 5 MB, and copy a PNG file in File Explorer. In Activity, select the screenshot and press **Space**; press **Up** and **Down** to browse onto the text and the file. In the text, select a line with the mouse and press **Ctrl+C**, then **Tab** into the text, **Ctrl+A**, **Ctrl+C**. Close with **Space**, open again, and close with **Esc**. Repeat at 150% display scale, in light and dark. | The dialog opens at once and the screenshot appears whole, scaled to fit, with "3840 × 2160" and its size. The text shows its beginning with "Showing the first 1 MB of 5 MB"; the file shows "Files have no preview". Each copy puts the text on the clipboard, and no new entry appears in Activity. Space and Esc close it with the table focused on the same row. At 150% and in both themes the image is sharp and nothing is clipped. | |
| 21 | During a large upload, edit a server name. Pause and resume monitoring from the tray, then return to Activity. | Progress updates leave the field focused and its draft intact. The header follows the tray. Activity shows the current upload progress or its final status. | |
| 21a | In Activity use **Ctrl+F** to find an uploaded file. Click its copy icon and paste into a text editor. Select the row, press **Ctrl+C**, and paste again. Double-click an image or text entry and close the preview. | Both copies show a confirmation and paste the full remote path without creating a new entry. The preview returns to the same row. | |
| 22 | On a new server's host key prompt, press **Esc**. Try the connection again. | The prompt closes, the upload keeps waiting, and the next connection still asks for approval. | |

## Display language

Use a test server and non-sensitive clipboard data. Run the checks in both
directions between **English** and **简体中文**. Use **Settings → General →
Language** or **设置 → 常规 → 语言**. Record each result with the build above.

| # | Steps | Expected | Result |
|---|-------|----------|--------|
| 23 | Launch a fresh test account with Simplified Chinese preferred, then one with English preferred. Also check a preference list with only an unsupported language. | System (跟随系统) is selected. The window, tray and first two rule names match the first supported language. With no match, the app uses English. | |
| 24 | With monitoring on, use Tab and the arrow keys to choose a different language and press Enter. Hover over the tray icon and open its menu. Switch back. | The open page, sidebar, tooltip and menu change immediately. The selector retains focus, the active server stays checked and monitoring keeps running. | |
| 25 | Choose a fixed language, quit and relaunch, then start hidden at login. Open the window from the tray. Return to System and change the Windows display preference. | Even before opening the window, the tray uses the saved choice. The window matches. System follows the new preference when Windows reports it, including after signing in again. | |
| 26 | Set notifications to All and start a large test upload. Switch languages during transfer. Click the completion notification. Repeat with an unreachable test server. | The upload finishes once. The notification uses the new language, with the same name and path as Activity. Copied text follows the original template. Both notifications open Activity. A failure keeps the original server detail. | |
| 27 | Edit a server's authentication and conflict policy, change language and return to the editor. Browse all pages and open a preview at 860 × 560 with 150% Windows scaling in both themes. | Draft choices, rules and history names stay intact. Chinese glyphs, labels and focus rings are readable. Controls remain usable with the keyboard and no required text is clipped. | |

## Notes

Record failures, timings (for item 1, the delay before the entry appears), and
anything unexpected here.
