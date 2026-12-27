# Releasing Vardiya

Releases are built locally on an Apple silicon Mac and uploaded with `gh`. That script is the only
release path. The "Release artifacts" workflow can be started by hand to get builds from clean runners; it never
publishes.

## Steps

1. `scripts/bump-version.sh 0.9.0` updates every file that carries the version (`build/config.yml`, both
   macOS plists, the Windows `info.json`, manifest and NSIS defines, `internal/collect.AppVersion`). The update
   checker compares this number with the latest GitHub release, so it must match the tag.
2. Commit the bump on `main`.
3. Write release notes (Turkish first, English below) to a file, e.g. `dist/notes.md`.
4. `NOTES=dist/notes.md scripts/release.sh 0.9.0 --publish` runs the Go tests and the frontend build, then
   builds the macOS zip, the Windows exe and the NSIS installer into `dist/`, tags `v0.9.0`, pushes the tag
   and creates the GitHub release with all three files. It also rewrites `Casks/vardiya.rb` with the new
   version and the zip's sha256. Without `--publish` it only builds.
5. Commit `Casks/vardiya.rb` and push `main`. Only after this does `brew upgrade --cask vardiya` see the new version.

Tools needed: Go 1.26, Node 20, `~/go/bin/wails3` (v3.1.0), `makensis` (`brew install makensis`) for the installer, `gh` logged in.

## Artifacts

| File | Platform | Notes |
|---|---|---|
| `Vardiya-v<ver>-macos.zip` | macOS 12+, Apple silicon | Unsigned; the Homebrew cask removes the quarantine flag |
| `Vardiya-v<ver>-windows-amd64-setup.exe` | Windows 10/11 x64 | NSIS installer, bootstraps WebView2 if missing |
| `Vardiya-v<ver>-windows-amd64.exe` | Windows 10/11 x64 | Portable single exe |
| `Vardiya-v<ver>-browser-extension.zip` | Chromium browsers, Firefox | See [extension/README.md](../extension/README.md) |

## Known gaps

- **Code signing.** No certificate has been bought yet, so releases are unsigned (see below). Until then the
  README tells users how to open the app.
- **Intel Macs.** The macOS build is arm64 only; the cask declares `depends_on arch: :arm64`.
- **Windows** is cross-built and has not been verified on real hardware for every release; run
  [WINDOWS-TEST.md](WINDOWS-TEST.md) on a Windows machine before announcing a release.

## Code signing

`scripts/release.sh` signs when these are set and says so when they are not. Keep certificates and passwords out
of the repository. The signing steps have not been run with a real certificate yet: check the first signed build
on a clean machine before publishing it.

- **macOS** (Apple Developer Program): install the "Developer ID Application" certificate in the login keychain, run
  `xcrun notarytool store-credentials vardiya` once, then
  `MACOS_SIGN_IDENTITY="Developer ID Application: ..." MACOS_NOTARY_PROFILE=vardiya scripts/release.sh ...`.
  Afterwards remove the quarantine workaround from `Casks/vardiya.rb`.
- **Windows** (a code signing certificate as a `.pfx`): `brew install osslsigncode`, then
  `WINDOWS_SIGN_PFX=... WINDOWS_SIGN_PASS_FILE=... scripts/release.sh ...`. Certificates on a hardware token or in a
  cloud service need their own signing tool in `sign_windows`.

An in-app updater should wait for signing: replacing the app with an unsigned download would bring the system
warnings back on every update.

## Homebrew tap

The repository itself is the tap (cask in `Casks/`), so no separate `homebrew-*` repo is needed:

```bash
brew tap batuhankiskac/vardiya https://github.com/batuhankiskac/Vardiya
brew install --cask vardiya
```

Check a cask change locally before pushing:

```bash
brew tap vardiya/local "$(pwd)"          # taps the local checkout (commit first)
brew style --cask vardiya/local/vardiya
brew install --cask --appdir="$(mktemp -d)" vardiya/local/vardiya
brew untap vardiya/local
```
