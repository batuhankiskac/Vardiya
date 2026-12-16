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
internal/profile     ana profil (YAML, kararlı olgu kimlikleri), doğrulama, CV metninden içe aktarma
internal/match       sert filtreler, ön eleme (gömme/BM25), LLM rubrik puanlaması
docs/                SPEC ve kurgusal örnek profil (profile.example.yaml)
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

## v0.3: profil ve eşleştirme

- **Profil** (sol menü): bölüm bölüm editör (eğitim, deneyim, projeler, beceriler, diller, tercihler, cevap bankası), "Ham YAML" sekmesi
  ve "CV metninden içe aktar". Profil `os.UserConfigDir()/Vardiya/profile.yaml` içinde durur (önceki sürüm `.bak`); depoda kişisel veri yok,
  biçim için [docs/profile.example.yaml](docs/profile.example.yaml) (kurgusal kişi). Her madde kararlı bir kimlik taşır (`proj.webserv.b2`);
  metni düzenleyebilirsin, kimlik değişmez. Kimliksiz yeni kayıtlara kayıtta kimlik verilir.
- **CV'den içe aktarma**: CV metnini yapıştır; "kaliteli" sağlayıcı yalnızca CV'de yazanı yapılandırır, her kayıt CV'den birebir alıntıyla
  gelir (alıntısı CV'de olmayan kayıt, alıntıda olmayan sayı ve CV'de geçmeyen teknoloji koddan elenir). Kayıt başına onaylarsın; zaten
  profilde olanlar işaretsiz gelir.
- **Eşleştirme** (Gelen Kutusu > Eşleştir): 1) sert filtreler (kodla; tür, şehir/uzaktan, rol, sınıf, mezuniyet, dil, not ortalaması,
  son tarih, kıdem; ilan bir şey söylemiyorsa elemez, hangi filtrenin neden elediği kayıtlıdır), 2) yerel ve ücretsiz ön eleme
  (Ollama'da `bge-m3` varsa kosinüs benzerliği, yoksa Türkçe/İngilizce BM25 anahtar kelime örtüşmesi), 3) en iyi N aday (varsayılan 40)
  veya seçili ilan LLM ile gereksinim gereksinim değerlendirilir; 0-100 puan koddan çıkar. Sonuç ilan metni + profil sürümü + istem
  sürümüyle önbelleklenir; profil değişince sonuçlar "eski" işaretlenir ve "Yeniden eşleştir" önerilir.
- Gelen Kutusu: "Uygunluk" sıralaması, listede puan rozeti, "Sadece bana uygun" (eşik Profil > Eşleştirme ayarları'nda), "Elenenleri gizle",
  ayrıntıda gereksinim tablosu (kanıt kimlikleriyle), eksikler ve sert filtre sonucu. "Ayrıştırılan bilgiler > Düzenle" ile çıkarılan alanlar
  (tür, şehir, sınıf koşulu, mezuniyet, not ortalaması ...) elle düzeltilir; elle girilen değer kalıcıdır.
- Canlı kontrol: `go run ./cmd/matchcheck -db <veritabanı KOPYASI> -pre 400` (ücretsiz aşamalar) ve `-ids 1,2,3 -max-calls 6` (LLM; örnek profille).

## Komut paleti, kurulum, görünümler, yedek

- **Komut paleti** (Cmd/Ctrl+K): ekranlar, eylemler (Tümünü çek, Eşleştir, Ayrıştır, URL ile ekle, tema), kayıtlı görünümler ve ilanlar (başlık/şirket) üzerinde bulanık arama. `?` tüm kısayolları listeler; Cmd/Ctrl+1-4 ekranlar arası geçer.
- **Kurulum sihirbazı**: profil yok ve yönlendirilmiş sağlayıcı yoksa ilk açılışta çıkar (sağlayıcı, profil, tercihler, ilk çekme); her adım atlanabilir, bitişi `settings.onboarding.done` ile saklanır, Ayarlar > Veri'den yeniden açılır.
- **Kayıtlı görünümler**: Gelen Kutusu'ndaki yer imi düğmesi filtreyi adla kaydeder (`saved_searches`, migration 0301). Sol menüde canlı sayı ve "son bakıştan beri yeni" rozeti (`first_seen_at > last_viewed_at`) görünür.
- **Veri** (Ayarlar): zip yedeği = `vardiya.db` (VACUUM INTO kopyası) + `profile.yaml` + `applications/` + `manifest.json`; başka hiçbir dosya (API anahtarları zaten anahtarlıkta) girmez. İçe aktarma ve sıfırlama önce `backups/` altına otomatik yedek alır, sonra `pending/` altında hazırlanır ve uygulama yeniden açılırken (`backup.ApplyPending`, veritabanı açılmadan önce) uygulanır.
- Pencere boyutu/konumu (`ui.window`), son ekran (`ui.screen`) ve tema (`ui.theme`) `settings` tablosunda tutulur.
