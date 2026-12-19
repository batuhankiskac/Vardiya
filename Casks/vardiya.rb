# Homebrew cask for Vardiya, served from this repository as a tap:
#   brew tap batuhankiskac/vardiya https://github.com/batuhankiskac/Vardiya
#   brew install --cask vardiya
#
# Maintainer notes:
# - scripts/release.sh rewrites `version` and `sha256` after building the
#   macOS zip; do not edit them by hand during a release.
# - The build is arm64 only (Apple silicon) and not code-signed, so the
#   quarantine flag is removed after install; without that Gatekeeper refuses
#   to open the app. Drop the postflight once releases are signed/notarized.
# - The zip contains `vardiya.app` (lower case, Wails output name); it is
#   installed as `Vardiya.app` so Spotlight/Launchpad show the product name.
cask "vardiya" do
  version "0.9.0"
  sha256 "158079ee2d8f802799c71bdf7df5465d041f9430086a7ca11501bfb21c2eb66a"

  url "https://github.com/batuhankiskac/Vardiya/releases/download/v#{version}/Vardiya-v#{version}-macos.zip"
  name "Vardiya"
  desc "Local-first job search app: collect postings, match them to your profile"
  homepage "https://github.com/batuhankiskac/Vardiya"

  livecheck do
    url :url
    strategy :github_latest
  end

  depends_on arch: :arm64
  depends_on macos: :monterey

  app "vardiya.app", target: "Vardiya.app"

  # Legacy `postflight` on purpose: declarative postflight_steps cannot see
  # `appdir` (Homebrew 7), and `brew install --appdir=...` must keep working.
  # `brew style` flags this (Cask/InstallSteps); that only matters for the
  # official tap. Revisit when Homebrew offers an appdir base for steps.
  postflight do
    system_command "/usr/bin/xattr",
                   args: ["-dr", "com.apple.quarantine", "#{appdir}/Vardiya.app"],
                   sudo: false
  end

  zap trash: [
    "~/Library/Application Support/Vardiya",
    "~/Library/Caches/com.batuhankiskac.vardiya",
    "~/Library/Preferences/com.batuhankiskac.vardiya.plist",
    "~/Library/WebKit/com.batuhankiskac.vardiya",
  ]

  caveats <<~EOS
    Vardiya is not code-signed yet; the cask removes the quarantine flag so
    macOS lets it open. Your data stays in ~/Library/Application Support/Vardiya.
  EOS
end
