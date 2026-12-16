# Vardiya

Staj ve iş ilanlarını şirketlerin herkese açık ATS panolarından, Youthall'dan ve elle eklenen adreslerden (Greenhouse, Lever, Ashby,
SmartRecruiters, Recruitee, Workable) tek bir yerel havuzda toplayan kişisel masaüstü uygulaması.
Go + Wails v3.1.0 + React/TypeScript. Yol haritası ve kurallar: [docs/SPEC.md](docs/SPEC.md).

## Gereksinimler

- Go 1.26+ (`go.mod`), Node 20+ / npm
- Wails CLI v3.1.0: `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0` (`~/go/bin` PATH'te olmalı)

## Çalıştırma ve derleme

```sh
wails3 dev        # geliştirme modu (Vite + canlı yeniden yükleme)
wails3 build      # bağlamaları üretir, frontend'i ve bin/vardiya'yı derler
./bin/vardiya
```

Veriler `os.UserConfigDir()/Vardiya/vardiya.db` içinde durur (macOS: `~/Library/Application Support/Vardiya`).
İlk açılışta veritabanı boşsa uygulama tüm kaynakları otomatik çeker.

## Kontroller

```sh
go vet ./...
go test ./...                 # adaptör fixture testleri, store/filtre, normalize/dedup (ağ kullanmaz)
(cd frontend && npm run build)
go run ./cmd/fetchcheck       # gerçek ağ: tüm listeyi geçici bir db'ye çeker, sayıları yazar
```

## Düzen

```
main.go              Wails uygulaması, pencere, servis kaydı
data/companies.yaml  elle doğrulanmış şirket → ATS listesi (binary'ye gömülü)
internal/model       düz veri tipleri (TS bağlamalarının kaynağı)
internal/store       SQLite (modernc), numaralı migration'lar, filtre → SQL, FTS5 arama
internal/sources     ATS adaptörleri + testdata/ fixture'ları
internal/collect     eşzamanlı toplama, host başına hız sınırı, normalize, dedup, sanitize
internal/textnorm    Türkçe harf katlama (dedup ve arama aynı kuralı kullanır)
services/            Wails'e bağlı ince servisler (JobService, SourceService, SystemService)
cmd/fetchcheck       canlı entegrasyon kontrolü
frontend/            React 18 + Tailwind v4 + küçük shadcn tarzı UI kiti
```

Şirket eklerken: slug'ı ilgili ATS'nin herkese açık uç noktasında canlı doğrulayın, yalnız gerçek ilan
dönenleri ekleyin ve `go run ./cmd/fetchcheck -only <slug>` ile kontrol edin.

## v0.2: sağlayıcılar ve ayrıştırma

- **Sağlayıcılar** (Ayarlar): OpenAI uyumlu (OpenAI, Mistral, OpenRouter, NVIDIA NIM, Gemini, DeepSeek, Groq, Ollama, LM Studio),
  Anthropic API ve abonelik CLI'ları (`claude -p`, `vibe -p`, `opencode run`). API anahtarları yalnız işletim sistemi
  anahtarlığında ("Vardiya" servisi) durur. CLI sağlayıcıları kullanıcının kendi aboneliğini kullanır, kişisel kullanım içindir.
- **Yönlendirme**: "toplu" (ayrıştırma) ve "kaliteli" (CV/mektup, sonraki sürüm) için ayrı sağlayıcı+model.
- **Ayrıştırma**: "Ayrıştır" (seçili), "Listeyi ayrıştır" (filtre), isteğe bağlı otomatik (yeni ilanlar). SQLite kuyruğu yeniden
  başlatmada kaldığı yerden sürer; sonuçlar `llm_cache` içinde saklanır (aynı ilan metni ikinci kez sağlayıcıya gitmez).
  Kanıt alıntısı ilan metninde bulunmayan "belirsiz" alanlar (son tarih, sınıf, ortalama, uzaktan) atılır; kullanıcı/JSON-LD
  değerleri ezilmez.
- **Youthall**: sitemap + JSON-LD, en az 2 sn arayla, robots.txt'e uyar, artımlı (bir çalışmada en fazla 60 sayfa).
- **URL ile ekle**: herhangi bir ilan adresi; kaynak "Elle eklendi".
- Canlı kontrol: `go run ./cmd/extractcheck -youthall 8` ve `-extract 3 -provider cli_claude -model haiku` (geçici db kullanır).
