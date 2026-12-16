# Vardiya

Staj ve iş ilanlarını şirketlerin herkese açık ATS panolarından (Greenhouse, Lever, Ashby,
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
