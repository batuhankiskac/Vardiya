# Vardiya

> **Türkçe özet:** Vardiya, Türkiye'de iş arayan herkes için (hemşire, muhasebeci, öğretmen, satış danışmanı, depo çalışanı, tasarımcı, yazılımcı, öğrenci, yeni mezun, deneyimli ya da kariyer değiştiren) yerel çalışan bir masaüstü iş arama uygulamasıdır. İlanları herkese açık kaynaklardan tek bir yerel havuzda toplar, profiline göre sıralar, neden uyduğunu (ya da uymadığını) gösterir ve istersen başvuru paketini (CV, ön yazı, form cevapları) hazırlar. **Başvuruyu hep sen gönderirsin**; verilerin bilgisayarında kalır, API anahtarların işletim sisteminin anahtarlığında durur. Arayüz Türkçe ve İngilizcedir. Kurulum: macOS'ta `brew tap batuhankiskac/vardiya https://github.com/batuhankiskac/Vardiya && brew install --cask vardiya`, ya da [Releases](../../releases) sayfasından indirin.

A local-first desktop app for anyone in Turkey searching for a job: any profession, any career stage.

Vardiya collects postings from public job boards and company career pages into one local pool, ranks
them against your profile, shows *why* each one fits (or doesn't), and drafts an application package
(tailored one-page CV, cover letter, form answers, missing-keyword check) that you edit and submit
yourself. The UI is in Turkish and English.

![Today: new jobs that roughly fit, without an AI provider](docs/screenshots/today.png)

| Inbox | Application package |
|---|---|
| ![Inbox with approximate fit](docs/screenshots/inbox.png) | ![CV prepared from the profile](docs/screenshots/application.png) |

*The person and the jobs in the screenshots are fictional.*

## Features

- **One pool, many sources**: Turkish platforms (Kariyer.net, SecretCV, İŞKUR, Youthall), remote-work feeds, company ATS boards
  (Greenhouse, Lever, Ashby, Workable, SmartRecruiters, Recruitee) and any posting URL you add by hand. Polite fetching: per-host
  rate limits, `robots.txt` respected. New JSON/RSS sources can be added with a YAML file, no Go code ([docs/SOURCES.md](docs/SOURCES.md)).
- **Any profession**: 20 role categories (healthcare, education, finance, sales, logistics, trades, hospitality, legal, tech and more).
  Student-only features (programme calendar, class-year/GPA filters, internship fields) and tech-only sources switch on only when
  your profile calls for them.
- **Explainable matching**: hard filters in code (type, city/remote, role, seniority, language, deadline), a free local pre-rank,
  then an LLM scores the best candidates requirement by requirement. Unknown never excludes a posting.
- **Works without AI**: an approximate fit from your target roles and skills, and a CV made of your own bullets, are worked out
  on your computer. A provider adds the detailed score, rewriting and the cover letter.
- **Browser extension**: sends the job open in your browser to the app with one click ([extension/](extension/README.md)).
- **No fabrication**: generated CVs and letters may only select, reorder and rephrase facts from your own profile; a validator
  flags numbers, dates and skills that are not in it.
- **Tracking**: application states, deadlines, follow-up reminders, interview preparation, funnel insights, optional IMAP reply detection.
- **Profile**: education, experience, skills, languages, certifications, driving licences and professional licences, preferences
  (salary, notice period, shift work, relocation), role-specific variants.

## Install

**macOS (Apple silicon) with Homebrew:**

```bash
brew tap batuhankiskac/vardiya https://github.com/batuhankiskac/Vardiya
brew install --cask vardiya
```

`brew upgrade --cask vardiya` updates it later. Or download the latest build for macOS or Windows from the
[Releases](../../releases) page. Builds are not code-signed yet: on macOS right-click → Open the first time
(the Homebrew cask handles this for you); on Windows choose "More info → Run anyway" in SmartScreen.
Intel Macs are not supported by the prebuilt app yet; build from source instead.
On first launch a short wizard asks where you are in your career, what you are looking for and (optionally) connects an AI provider.

## Build from source

Requirements: Go 1.26+, Node 20+, the Wails CLI v3.1.0 (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`, with `~/go/bin` on `PATH`)
and optionally [Typst](https://typst.app) for PDF CVs (the app can install it with one click; `brew install typst` / `winget install --id Typst.Typst` also work).

```sh
wails3 dev        # development mode (Vite + live reload)
wails3 build      # generates bindings, builds the frontend and bin/vardiya
./bin/vardiya
```

Checks (no network needed):

```sh
go vet ./...
go test ./...
(cd frontend && npm run build)
(cd frontend && npm run e2e:build && npm run e2e)   # browser tests; once: npx playwright install chromium
```

## AI providers: bring your own

The AI features (posting extraction, match scoring, CV/letter drafting, CV import) are optional. Vardiya has no server and no
account; you connect whatever you already have:

- **Your own subscription** through a CLI you have installed (Claude Code, OpenAI Codex / ChatGPT, Antigravity, Gemini CLI,
  GitHub Copilot CLI, Qwen Code, Grok Build, Mistral Vibe, opencode). Vardiya only starts the CLI; it never touches its login.
- **A plan key**: OpenCode Go, Kimi Code, Z.ai GLM Coding Plan (gray area: these plans target coding tools; the app says so).
- **Your own API key**: OpenAI, Anthropic, Gemini, Mistral, DeepSeek, xAI, OpenRouter, Vercel AI Gateway, Groq, Cerebras,
  Together, Fireworks, SambaNova, NVIDIA NIM, Hugging Face, Nebius, Novita, OpenCode Zen, Moonshot, Z.ai, Alibaba Model
  Studio, MiniMax, Cohere, Azure OpenAI or any other OpenAI-compatible address.
- **A local model**: Ollama, LM Studio.

Without any provider the app still collects, searches and filters postings, shows an approximate fit and prepares a CV from
your own bullets.

## Privacy

- All data (postings, profile, applications) stays on your computer, in your user config folder.
- API keys are stored only in the operating system keychain, never in the database, backups or the repository.
- Vardiya never submits an application and never fills a form on a website. It finds, ranks and drafts; you apply.
- The browser extension link is off until you switch it on; then the app listens on this computer only (127.0.0.1) and accepts
  only an extension that has your token.
- The only network traffic is fetching public job pages, calls to the AI provider you configured, a daily check for a new
  version on GitHub (can be switched off in the settings), the Typst download when you click install and, if you set it up, reading your mailbox over IMAP.

## Project layout

See [docs/SPEC.md](docs/SPEC.md) for the technical contract and roadmap, [docs/GENERALIZE.md](docs/GENERALIZE.md) for the
profession-neutral design, [docs/DESIGN.md](docs/DESIGN.md) for the UI system and [docs/FEATURES.md](docs/FEATURES.md) (Turkish) for
per-version feature notes.

```
main.go              Wails app, window, service registration
data/companies.yaml  hand-verified company → ATS list (embedded in the binary)
internal/            model, store (SQLite), sources, collect, profile, match, apply, typst, roles, ...
services/            thin Wails-bound services
cmd/fetchcheck       live integration check for sources
frontend/            React 18 + Tailwind v4 UI (Turkish and English)
```

## Contributing

Contributions are welcome, especially new job sources and testing with non-tech professions. Read
[CONTRIBUTING.md](CONTRIBUTING.md) first.

## License

[MIT](LICENSE) © 2026 Batuhan Kıskaç.
