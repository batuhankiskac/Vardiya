# Bug Hunt Ledger

## Targets (current round)
| rank | unit | why | categories |
|---|---|---|---|
| 1 | `services/` | coverage %37.9, Wails API boundary | ERR, STATE, BND |
| 2 | `internal/pdftext/` | coverage %0, parsing boundary | BND, ERR, RES |
| 3 | `internal/webfetch/` | network boundary | SEC, RES, BND |
| 4 | `internal/store/` | DB katmanı, %60.5 | CONC, STATE, ERR |
| 5 | `internal/pipeline/` | %61.4 | STATE, ERR, CONC |
| 6 | `internal/typst/` | %60.0 | SEC, BND |
| 7 | `internal/interview/interview.go` | 874 satır | STATE, BND |
| 8 | `internal/apply/` | 819+634 satır | ERR, STATE, SEC |
| 9 | `internal/emailimport/response.go` | untrusted input | BND, SEC, ERR |
| 10 | `internal/update/` | self-update, güvenlik kritik | SEC |
| 11 | `main.go` | churn 23 | STATE, CONC |
| 12 | `internal/model/model.go` | churn 17, %0 | BND, CONTRACT |

## Findings
| id | file:line | cat | defect (one line) | status | test / fix ref |
|---|---|---|---|---|---|
| WF-1 | internal/webfetch/fetch.go:102 | SEC | Redirect hedefinin robots.txt/URL validasyonu yapılmıyordu | fixed | TestBughuntWF1 PASS — per-hop CheckRedirect (SetRedirectPolicy, internal/collect/limiter.go) |
| WF-2 | internal/webfetch/fetch.go:157 | SEC | ValidHTTPURL iç IP'leri kabul ediyordu (SSRF) | fixed | TestBughuntWF2 PASS — publicHost(): IsLoopback/IsPrivate/IsLinkLocal + localhost + numeric host formları |
| SV-1 | services/email.go:347 | ERR | Parse hatası yutma iddiası | rejected | ParseMessage hiç non-nil error döndürmüyor (mime.go:141); ölü kod. 20.009-input fuzz, 0 hata |
| SV-2 | services/email.go:450 | ERR | Aynı iddia | rejected | SV-1 kök nedeni; `continue` ulaşılmaz |
| SV-3 | services/settings.go:154-158 | ERR | SaveProvider yarım commit + stale manager | fixed | TestBughuntSV3 PASS — keychain hatasında DB rollback + Invalidate |
| SV-4 | services/settings.go:173-178 | ERR | DeleteProvider `_ =` ile hata yutma (API key keychain'de kalıyor) | fixed | TestBughuntSV4 PASS — keychain önce silinir, hatalar errors.Join ile döner |
| SV-5 | services/profile.go:108-109 | ERR | CreateVariant partial write, cleanup yok | fixed | TestBughuntSV5 PASS — hata path'inde dosya silinir, önceki active pointer restore edilir |
| PT-1 | internal/pdftext/pdftext.go:76 | BND | viaGo recover'suz → malformed PDF app'i crash'ler | fixed | TestBughuntPT1 PASS — viaGoContext defer recover |
| PT-2 | internal/pdftext/pdftext.go:29 | BND | Pages resolve panic'i yakalamıyor | fixed | TestBughuntPT2 PASS — Pages defer recover → (0, err) |
| PT-3 | internal/pdftext/pdftext.go:69 | BND | /Count bounded loop → hang/infinite loop | fixed | TestBughuntPT3 PASS — gerçek page-tree walk + maxExtractPages=1000 + ctx check (<1ms) |
| PT-4 | internal/pdftext/pdftext.go:86 | BND | U+FFFD blanket strip → garbled check çalışmıyor | fixed | TestBughuntPT4 PASS — per-font phantom filter; gerçek decode hataları U+FFFD olarak kalır |
| PT-5 | internal/pdftext/pdftext.go:29 | BND | Pages deklareli /Count'u çapraz kontrol etmiyor | fixed | TestBughuntPT5 PASS — Pages gerçek /Page leaf sayar (depth≤1024, node≤65536, cycle-safe) |
| ST-1 | internal/store/jobs_csv.go:38-52 | CONC | JobsCSV export tek connection'ı kilitliyor | fixed | TestBughuntST1 PASS — keyset-paginated batch (LIMIT 500), rows kapanır sonra yazılır |
| ST-2 | internal/store/llmstore.go:279,235 | CONC | CompleteItem/FailItem sessiz no-op | fixed | TestBughuntST2 PASS — RowsAffected kontrolü → ErrNotFound |
| ST-3 | internal/store/jobs.go:268-345 | CONC | GetJob/GetTracking torn read | fixed | TestBughuntST3 PASS — kısa read transaction; aynı pattern SourceRun/UnscoredIDs/ListJobs/savedSearches'a da uygulandı |
| ST-4 | internal/store/applications.go:25-46 | CONC | SaveApplication upsert+read-back atomik değil | fixed | TestBughuntST4 SKIP (gap kapanmış, force edilemiyor — fixed davranış; revert edilirse FAIL) — tek transaction |
| WF-3 | internal/collect/collect.go:102 | SEC | ~~Collector default client NewPoliteClient'ı bypass ediyor~~ — mekanizma yanlış: NewPoliteClient zaten policy kurmuyor; policy yalnız webfetch.New ile per-instance kuruluyor | rejected | fix2-wf3 empirik kanıt: unwired NewPoliteClient ile inline client field-identical, ikisi de 302→loopback takip ediyor. AYRICA bakınız WF-5 |
| WF-4 | internal/update/update.go:136 | SEC | Self-update client CheckRedirect yok iddiası | rejected | fix2-wf4: akış check-only (binary indirilmiyor); SafeReleaseURL scheme=https + host=github.com pinning yapıyor (update.go:127-130, services/update.go:111); redirect injection önce TLS kırılmasını gerektirir; request secret taşımaz |
| AP-1 | internal/apply/ats.go:53 | ERR | `pages, _ := pdftext.Pages(pdf)` hatayı yutuyor → pages=0, `pages<=1` check'i yanlış geçiyor | fixed | TestBughuntAP1 PASS — pdftotext/poppler bozuk xref'i onarınca Extract başarılı ama Pages hata veriyor; CheckPDF artık hatayı propagate ediyor (fail closed) |
| TY-1 | internal/typst/typst.go | ERR | count() Pages hatasını 0 sayfa sayıyor iddiası | rejected | fix2-ty1: count() yalnız typst'in kendi compile output'unu görüyor (tüm caller'lar böyle); hata branch'i üretimde ulaşılmaz; empirik probe (minimal/fixture/600-bullet CV) doğru sayım + nil error |
| WF-5 | internal/collect/collect.go:101-105 + main.go | SEC | Collector'un HTTP client'ı redirect hedeflerini re-validate etmiyordu | fixed | TestBughuntWF5 PASS (negatif: 302→loopback reddedilir; pozitif: public redirect takip edilir) — additive `ClientHook` Options alanı + main.go'da `webfetch.New(d)` wiring'i (import cycle nedeniyle composition root'ta; davranış farkı yalnız redirect hop'ları). Not: cmd/fetchcheck dev tool'u hâlâ unwired (flagged, kapsam dışı) |

## Eliminated bug classes
| pattern | instances fixed | rule file |
|---|---|---|
| Parsing kütüphanesi panic'ini contain etmemek (untrusted input → crash) | 2 (viaGoContext, Pages); ledongthuc/pdf başka yerde kullanılmıyor | — (recover pattern'i yerleşik) |
| Dosya-declared sayıyla bounded loop, kap/context yok | 1 (pdftext page loop); repo taramasında başka instance yok | — |
| Undecodable glifleri sessizce strip etmek (downstream detector'u kör etmek) | 1 (viaGo U+FFFD); başka strip instance yok | — |
| Redirect'i hedefi re-validate etmeden takip etmek | 1 (webfetch production wiring); açık kalan: WF-3, WF-4 | — |
| URL validator'ının iç adresleri kabul etmesi | 1 (ValidHTTPURL/publicHost); intentional exception: internal/match/vector.go:80 (local Ollama) | — |
| Cross-boundary write'da (DB+keychain) DB tarafını önce commit edip hata path'inde compensate etmemek | 2 (SaveProvider, SaveIMAP — services/email.go) | — |
| Commit path'inde `_ =` ile hata yutmak | 1 (DeleteProvider); kalan `_ =` siteleri best-effort bookkeeping, farklı şekil | — |
| Çok adımlı dosya orkestrasyonunda sonraki adım hatasında cleanup yok | 1 (CreateVariant) | — |
| Streaming rows'ları external consumer'a yazarken tek connection'ı tutmak | 1 (JobsCSV); başka instance yok | — |
|Outcome UPDATE'inde RowsAffected kontrolsüz sessiz no-op | 1 (CompleteItem/FailItem); şirket/tracking update'leri zaten pattern'i kullanıyor | — |
| Mantıksal olarak ilişkili okumaları ayrı non-transactional query'lerle yapmak (torn read) | 6 (GetJob, GetTracking, SourceRun, UnscoredIDs, ListJobs, savedSearches) | — |
| Write sonrası ayrı, atomik olmayan read-back | 1 (SaveApplication) | — |

## Yield
| round | units | findings | confirmed | rejected | critical | approx cost |
|---|---|---|---|---|---|---|
| 0 (gate) | tüm repo | vet/tsc/test temiz | - | - | - | düşük |
| 1 (review+confirm) | services, pdftext, webfetch, store | 16 | 14 | 2 | 6 | 4 review + 4 confirm child |
| 2 (fix) | 4 paket | 14 fixed (13 PASS + 1 SKIP) + 1 bonus (SaveIMAP) | - | - | - | 4 fix child + root gate |
| 3 (mini-tur: cross-package notlar) | collect, update, apply, typst | 4 | 1 fixed (AP-1) | 3 (WF-3 mekanizma yanlış, WF-4 check-only+pinning, TY-1 unreachable) | - | 4 confirm+fix child; WF-5 açık soru çıktı |
| 4 (WF-5) | collect + main.go | 1 | 1 fixed | 0 | - | 1 confirm+fix child + root gate |
| Stop rule | Yield düştü. Broad hunting durduruldu; kalan hedefler (pipeline, interview, emailimport, main, model) ancak gerçek sinyalle (CI hatası, runtime error, kullanıcı raporu) ele alınacak. Açık bulgu kalmadı; residual riskler aşağıda. | | | | | |

## Residual risks (by design, kabul edildi)
- DNS rebinding: hostname'ler validator'da resolve edilmiyor; gerçek fix dial-time (Transport.DialContext) olur — bu pass'te kapsam dışı.
- Hex IP formları (0x7f000001) yakalanmıyor; decimal/octal covered.
- Redirect policy yalnız SetRedirectPolicy implement eden Doer'lar için geçerli.
- PT-4 collateral: Identity-H cmap fontlarda genuinely undecodable glif post-TJ phantom'dan ayırt edilemez ve onunla birlikte düşer (eski davranışla aynı); single-byte fontlar artık doğru yüzeyler.
- Pre-existing (bu turdan bağımsız): `go build ./...` root package ve build/ios için "function main is undeclared" hatası veriyor (Wails build-tag yapısı) — CI build invocation'ını kontrol etmek gerekebilir.
