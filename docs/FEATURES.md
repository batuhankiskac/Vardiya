# Vardiya — feature notes by version (Turkish)

Detailed per-version behaviour notes, moved out of the README. Technical contract and rules: [SPEC.md](SPEC.md). Profession-neutral modes: [GENERALIZE.md](GENERALIZE.md).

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

## v0.4: başvuru paketi

- **Başvuru hazırla** (Gelen Kutusu > ilan ayrıntısı) ya da sol menüde **Başvurular**: bir ilan için tek sayfalık CV, ön yazı, form cevapları, eksik anahtar kelimeler ve ATS kontrolü.
  Uygulama **hiçbir şey göndermez**; "İlana git / Başvuru sayfası" ilanı tarayıcıda açar, başvuruyu sen yaparsın ve "Başvuruldu" ile işaretlersin (ilanın durumu da güncellenir).
- **Uydurma yok**: model yalnızca profildeki olgu kimliklerini seçer, seçilenleri yeniden yazar ve kimlik gösterir; kod bilinmeyen kimlikleri atar. Doğrulayıcı (saf Go) çıktıdaki
  profilde/olguda olmayan sayı, yüzde, yıl, ay, teknoloji adı, özel ad/kısaltma, seviye iddiası ve jenerik ifadeleri işaretler (kırmızı = hiçbir yerde yok, sarı = profilin başka yerinde ya da ilanda var).
  İşaretler maddenin altında görünür, sessizce silinmez. İsteğe bağlı: "toplu" sağlayıcıyla tek çağrıda madde-kaynak tutarlılık kontrolü (Ayarlar > Başvuru paketi).
- **Düzenleme**: her madde kimliğiyle ve ana olguyla farkıyla görünür; metni değiştirirsin, sıralar, çıkarır ya da profilden madde eklersin. Önizleme (PNG) düzenlemeyle yenilenir.
  Senin düzenlemen her zaman kazanır: yeniden oluşturma bölüm bazında ve onay sorar. "PDF'i kaydet" kayıt penceresi açar, "Klasörde göster" `Vardiya/applications/<şirket>-<ilan>-<id>/` klasörünü açar.
- **Dil**: ilan diline göre TR/EN (değiştirilebilir). CV şablonu standart başlıklar kullanır (Education/Experience/... ya da Eğitim/Deneyim/...), tablo ve ikon yok, yazı tipi Typst'in gömülü Libertinus Serif'i (macOS ve Windows'ta aynı çıktı).
- **Typst** PATH'te aranır; yoksa Başvuru ekranından ya da Ayarlar > Başvuru paketi'nden tek tıkla kurulur (sürümü sabit, SHA-256 doğrulanır) veya yol verilir. Canlı kontrol: `go run ./cmd/applycheck -db <KOPYA> -profile <KOPYA> -job <id> -max-calls 8` (`claude` CLI: kaliteli görev sonnet, kontrol haiku).


## Programlar (yetenek programları takvimi)

- **Programlar** ekranı (Takip'ten sonra): büyük şirketlerin yaz stajı / uzun dönem staj / MT / yeni mezun programları (çoğu yılda bir açılır, bazıları aynı takvim yılı içinde birden çok kez). Takvim görünümü (12 aylık Gantt, bugün çizgisi) ve liste; tür, "bana uygun" ve "takip ettiklerim" filtreleri. Uygunluk profildeki sınıf (`ClassYearAt`) ve ortalamaya bakar; bilinmeyen hiçbir zaman dışlamaz.
- **Tarihler uydurulmaz.** Pencere `verified` (kullanıcının girdiği resmi tarih) ya da `estimated` (geçen yılın penceresi ileri taşınır, yoksa tipik ay aralığı). Tahminler çizgili çubuk ve "(tahmini)" ile görünür. `internal/programs/seed.yaml` yalnızca Youthall sayfası açılıp doğrulanmış programları içerir; sayfalarda makine-okunur başvuru tarihi olmadığından ay bilgisi sayfanın ay etiketinden gelir.
- **Takip et**: açılıştan N gün önce, açılınca ve kapanmadan 3 gün önce bildirim (anahtarlar tarihi içerir, aynı pencere bir kez bildirir; tracker'ın `notified` tablosu). **Açıldı mı?**: takip edilen programların sayfası uygulama açıkken saatlik döngüde, program başına en fazla günde bir kez okunur (nazik istemci, robots.txt); "Hemen Başvur" bağlantısı, JSON-LD `validThrough`/`Offer InStock` ya da "Başvurular henüz başlamadı" ifadesi durumu çevirir ve her açılışta bildirim gelir — aynı takvim yılındaki ikinci açılış da bildirilir (PG-15); canlı kontrolün tekilleştirme anahtarı açılış gününü içerir (`program:live:<id>:<gün>`), aynı açılışın tekrar kontrolü bildirimi yenilemez.
- Gelen kutusunda ilan, takip edilen bir programla şirket + program adı benzerliğiyle eşleşirse "Takip ettiğin program" rozeti görünür. "Program ekle" Youthall yetenek programı adresinden (Course JSON-LD + ay/sınıf etiketleri) ya da elle ekler. Tablolar: `programs`, `program_windows`, `program_tracking` (migration 0701).

## Komut paleti, kurulum, görünümler, yedek

- **Komut paleti** (Cmd/Ctrl+K): ekranlar, eylemler (Tümünü çek, Eşleştir, Ayrıştır, URL ile ekle, tema), kayıtlı görünümler ve ilanlar (başlık/şirket) üzerinde bulanık arama. `?` tüm kısayolları listeler; Cmd/Ctrl+1-9 ekranlar arası geçer.
- **Kurulum sihirbazı**: profil yok ve yönlendirilmiş sağlayıcı yoksa ilk açılışta çıkar (sağlayıcı, profil, tercihler, ilk çekme); her adım atlanabilir, bitişi `settings.onboarding.done` ile saklanır, Ayarlar > Veri'den yeniden açılır.
- **Kayıtlı görünümler**: Gelen Kutusu'ndaki yer imi düğmesi filtreyi adla kaydeder (`saved_searches`, migration 0301). Sol menüde canlı sayı ve "son bakıştan beri yeni" rozeti (`first_seen_at > last_viewed_at`) görünür.
- **Veri** (Ayarlar): zip yedeği = `vardiya.db` (VACUUM INTO kopyası) + `profile.yaml` + `profile.active` + `profiles/*.yaml` + `sources/*.yaml` (kullanıcının kendi kaynak dosyaları) + `applications/` + `manifest.json`; başka hiçbir dosya (API anahtarları zaten anahtarlıkta) girmez. İçe aktarma ve sıfırlama önce `backups/` altına otomatik yedek alır, sonra `pending/` altında hazırlanır ve uygulama yeniden açılırken (`backup.ApplyPending`, veritabanı açılmadan önce) uygulanır. Sıfırlama yalnız veritabanını siler; profil, `profile.active` ve profil varyantları kalır. İçe aktarma yedekteki `sources/*.yaml` dosyalarını da geri getirir. Otomatik yedek günlük/haftalık seçilebilir, son 10 `auto-*.zip` tutulur.
- Pencere boyutu/konumu (`ui.window`), son ekran (`ui.screen`) ve tema (`ui.theme`) `settings` tablosunda tutulur.

## v0.7: takip otomasyonu, analitik ve kaynaklar

- **Başvuru yanıtı e-postaları**: Takip ekranındaki "E-posta yanıtları" paneli, IMAP hesabındaki yeni başvuru onayı / mülakat daveti / teklif / ret e-postalarını (TR/EN) sınıflandırır, şirket eşleşmesiyle `applied → interview/offer/rejected` geçişlerini tek yönlü uygular (geri düşürmez, `job_state_history`'ye yazar, mesaj kimliğiyle tekrarlamaz); IMAP yapılandırılmışsa saatlik arka plan taraması da yapar. Tablo: `email_responses` (migration 1001).
- **Takip hatırlatmaları ve takvim**: Başvurudan 7 ve 14 gün sonra hâlâ `applied` olan ilanlar için "cevap yok" bildirimi (gelecekte sonraki adım planlıysa susar). Takip ekranından `.ics` takvimi dışa aktarma (son tarihler, sonraki adımlar, takip edilen program pencereleri; RFC 5545, 75 bayt katlama, UTC/tüm gün).
- **Huni analitiği ve puan kalibrasyonu**: İçgörüler > Huni sekmesi aşamaları, kaynak/rol kırılımını, yalnız puanlı (`ranked`) ilanların puan kovalarını ve yeterli başvuru örnekleminde eşik önerisini gösterir; oranlar başvuru kohortundan hesaplanır ve %100'ü aşmaz. Eşleştirme ayarlarında ağırlıklar ve durum değerleri düzenlenebilir; "Kaydet ve yeniden puanla" puanlı ilanları LLM'siz yeniden puanlar (`ScoreWith`, `RescoreRanked`; varsayılanlar `3/2/1`, `1/.5/.3/0`, sınır 1–100, varsayılan 60).
- **Mülakat hazırlığı ve şirket kartı**: Mülakat soruları şirket adı/web sitesi ve şirket notlarını bağlar, TR/EN dil seçimi vardır, "Sorulacak sorular" listesi ve yapılandırılmış geri bildirim rubriği (yapı/kanıt/sonuç/netlik) eklenir; eski kayıtlar uyumlu kalır. Şirket kartı aşamalara kaç ilanda ulaşıldığını, son durum değişimlerini ve not güncelleme zamanını gösterir.
- **Hedef şirket nöbeti**: Gelen kutusu ilan detayından "Şirketi takip et"; Kaynaklar ekranındaki "Takip edilen şirketler" listesi açık ilan sayısını ve kaldırmayı gösterir. Çekim sonrası takip edilen şirketin yeni ilanı için yerel bildirim gönderilir (`watch:<jobID>` tekilleştirme, `watched_companies` migration 1002).
- **Profil varyantları**: Profil ekranından rol bazlı varyant oluşturma (mevcut profili kopyalayarak), aktif varyantı değiştirme ve silme; varyantlar `profiles/<slug>.yaml` + `profile.active` olarak saklanır, aktif profil tüm eşleştirme/başvuru/içgörü işlerinde kullanılır, `profile.version` senkronlanır; başvuru kayıtları hangi varyantla üretildiğini taşır (migration 1003).
- **Kaynaklar**: SecretCV (robots uyumlu kategori sayfaları + JSON-LD, sorgu aramaları çekilmez) ve İŞKUR (stateless form POST + ilan detayı, işveren adı girişsiz gizli → İŞKUR) platformları eklendi; Eleman.net ToS kopyalamayı açıkça yasakladığı için eklenmedi. Doğrulanmış Workable panoları (`vertigogames`, `rapsodo`, `oredata`, `complead`, `hyperlab`) `companies.yaml`'a eklendi. İlk açılış ve zamanlanmış yenileme Youthall'ı da çalıştırır; FetchAll hata verse bile Youthall denenir.
- **Küçük iyileştirmeler**: Gelen kutusunda eski (stale) ilanlar varsayılan gizlenir ("Eskimiş ilanları gizle"), 60 günden eski ve dokunulmamış `new` ilanlar güvenli biçimde otomatik kapanır; cevap bankasından tek tek veya tüm cevapları kopyalama; Ayarlar > Veri'den günlük/haftalık otomatik yedek (son 10 `auto-*.zip` tutulur) ve tüm ilanları UTF-8 CSV olarak dışa aktarma (formül enjeksiyonu etkisizleştirilir).

## Yapay zekâsız kullanım, tarayıcı eklentisi

- **Yaklaşık uygunluk** (`internal/match/localfit.go`): sağlayıcı yokken "Eşleştir" hata vermez; ilanın meslek alanı (30), başlığın hedef unvanla örtüşmesi (30) ve ilanda geçen profil becerileri (en çok 30) toplanır. Üst sınır 90'dır, çünkü gereksinimler okunmamıştır. Gelen Kutusu'nda ve ayrıntıda `~` ile, soluk çubukla görünür; Bugün ekranı son 7 günün eşik üstü ilanlarını gösterir. Sağlayıcı bağlanınca yerini ayrıntılı puan alır.
- **Yapay zekâsız paket** (`internal/apply/local.go`): ilanla en çok (ve en nadir) kelimeyi paylaşan maddeler profildeki yazımıyla seçilir; en son işin en az bir maddesi hep kalır. Metin yeniden yazılmaz ve çevrilmez, ön yazı kullanıcıya bırakılır; daha önce yazılmış ön yazı silinmez.
- **Tarayıcı eklentisi** (`extension/`, `internal/clip`): kullanıcı düğmeye basınca açık sayfanın HTML'i uygulamaya gönderilir ve "URL ile ekle" ile aynı yoldan işlenir. Varsayılan kapalıdır; açıkken yalnız `127.0.0.1:47821` dinlenir, istek için eklenti kökeni, doğru `Host` ve anahtarlıkta duran 128 bit anahtar gerekir, CORS başlığı gönderilmez.
- **Proxy**: sistem proxy'si yerel bir adresteyse de kaynaklar çalışır; proxy arkasındaki hedefler için özel ağ koruması sürer.
