# Windows smoke test

Vardiya is cross-built for Windows on a Mac, so every release needs one pass on a real Windows 10/11 x64
machine. It takes about 15 minutes. Record the result (Windows version, pass/fail per line, screenshots of
failures) in the release's GitHub discussion or an issue.

## Install

- [ ] `Vardiya-v<ver>-windows-amd64-setup.exe` runs; SmartScreen "More info → Run anyway" works.
- [ ] On a machine without WebView2 the installer installs it (or it is already present on Windows 11).
- [ ] A Start menu entry and desktop shortcut exist; the app icon is the Vardiya logo, not a default icon.
- [ ] The portable `Vardiya-v<ver>-windows-amd64.exe` also starts from a plain folder.

## First run

- [ ] Window opens with its own title bar; nothing overlaps the window controls; the shortcut hint shows `Ctrl K`, not `⌘K`.
- [ ] Interface is Turkish on a Turkish Windows and English on an English one; Settings can switch it.
- [ ] Onboarding: choosing a DOCX CV fills the profile suggestions; the 5 first jobs step runs or explains why not.
- [ ] Data folder is created under `%APPDATA%\Vardiya` (vardiya.db, profile.yaml).

## Core flows

- [ ] Sources: "Şimdi çek" fetches at least Kariyer Kapısı and one remote source; counts update.
- [ ] Inbox: filters, search and the detail pane work; "Open original" opens the default browser.
- [ ] Settings → Providers: adding an API key provider stores the key (Windows Credential Manager) and "Test" succeeds.
- [ ] A subscription CLI that is installed (e.g. `claude`, `codex`) is detected; missing ones are hidden.
- [ ] Application package: CV preview renders; PDF export works when Typst is installed (`winget install --id Typst.Typst`) and shows a clear message when it is not.
- [ ] Reminders: a test notification appears in the Windows notification center.
- [ ] Tray icon: menu opens, "Bugün: N hatırlatma" entry is present, Quit exits the process (check Task Manager).
- [ ] Dates and times use the app's own pickers (no OS-locale date inputs).

## Update and uninstall

- [ ] With an older version installed, the update banner points to the newest release.
- [ ] Uninstall from "Apps & features" removes the program; user data in `%APPDATA%\Vardiya` is kept.
