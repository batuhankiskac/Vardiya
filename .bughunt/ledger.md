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
| WF-6 | internal/webfetch/fetch.go checkRedirect | STATE | Regression of WF-1: a redirecting robots.txt was checked against robots.txt again (recursion, or `Disallow: /` applied to robots.txt itself), so whole sites were refused | fixed | TestBughuntWF6 |
| WF-7 | internal/webfetch/fetch.go publicHost | SEC | WF-2 missed IPv6 literals with a zone and 100.64.0.0/10 | fixed | TestBughuntWF7 |
| WF-8 | internal/webfetch/robots.go | BND | A UTF-8 BOM hid the first User-agent group, so Disallow was ignored | fixed | TestBughuntWF8 |
| PT-6 | internal/pdftext/pdftext.go viaGo | BND | Regression of PT-4: words placed by separate TJ operators were glued together | fixed | TestBughuntPT6 |
| SV-6 | services/email.go SaveIMAP | ERR | A failed save rolled the settings back but had already reset the mailbox position | fixed | TestBughuntSV6 |
| MT-1 | internal/match/engine.go drain | ERR | One empty posting or one invalid LLM answer was treated as fatal and deleted the whole remaining rerank queue | fixed | TestBughuntMT1; llm.PermanentItem |
| MT-2 | internal/match/engine.go drain | STATE | Without a usable provider the best candidates lost their prefilter result | fixed | TestBughuntMT2 |
| PL-1 | internal/pipeline/extract.go BuildPatch | BND | A punctuation-only quote folded to "" and verified any value | fixed | TestBughuntPL1 |
| PL-2 | internal/pipeline/extract.go BuildPatch | BND | "5.000 TL" was accepted from a posting that says "35.000 TL" | fixed | TestBughuntPL2 |
| PL-3 | internal/pipeline/extract.go BuildPatch | CONTRACT | "unknown" was stored as a city | fixed | TestBughuntPL3 |
| R1-a | services/settings.go DeleteProvider | ERR | Fails where no keychain exists (Linux without Secret Service) | rejected | Linux is not a supported platform; missing keys are already tolerated |
| R1-b | main.go restoreWindow/trackWindow | STATE | Empty screen list, or saving after the window closed | rejected | Fit returns posOK=false; a zero size is refused |
| EM-1 | internal/emailimport/response.go | ERR | A declined offer or invitation ("not extend you a job offer") was classified as an offer or interview and moved the job | fixed | TestBughuntEM1, EM2, EMOutcomes |
| EM-2/3 | internal/emailimport/response.go | ERR | Boilerplate ("only shortlisted candidates", fraud warnings) was read as an interview or offer | fixed | TestBughuntEM2, EM3 |
| EM-4 | internal/emailimport/response.go messageBody | ERR | The candidate's own quoted text was classified as the employer's answer | fixed | TestBughuntEM4, EM4HTML |
| EM-5/6 | internal/emailimport/response.go | ERR | "cancel or reschedule" and "update your preferences" footers hid real outcomes for good | fixed | TestBughuntEM5, EM6 |
| EM-7 | internal/emailimport/response.go looksLikeDigest | ERR | "... iş ilanı başvurunuz hakkında" was skipped as a job digest | fixed | TestBughuntEM7 |
| EM-8 | internal/emailimport/mime.go | BND | An encoded sender name containing a comma was lost | fixed | TestBughuntEM8 |
| EM-9 | internal/emailimport/response.go cleanTitle | BND | A byte offset from the lower-cased copy cut the title in the wrong place, or panicked and crashed the app on every start | fixed | TestBughuntEM9* |
| EM-10 | services/email.go matchResponseTarget | SEC | A reply from another tenant of a shared ATS domain changed the wrong company's job | fixed | TestBughuntEM10 |
| AP-2 | internal/apply/validate.go numbersIn | BND | "%40" was read as 40: true percentages rejected, invented ones accepted | fixed | TestBughuntAP2, APNumbers |
| AP-3 | internal/apply/validate.go numbersIn | BND | Month and day digits of dates grounded invented counts | fixed | TestBughuntAP3 |
| AP-4 | internal/apply/corpus.go | BND | Phone and link digits grounded invented quantities in letters | fixed | TestBughuntAP4, AP4Phone |
| AP-5/8 | internal/apply/engine.go Regenerate, Generate; extras.go SetTemplate | STATE | Saved a snapshot taken before the model call: edits and status lost, deleted packages came back | fixed | TestBughuntAP5, AP5Status, AP8 |
| AP-6 | internal/apply/engine.go WriteFiles | STATE | An old cover letter or answers file stayed in the folder after the section was cleared | fixed | TestBughuntAP6 |
| AP-7 | internal/apply/validate.go | BND | "1.5 million" did not match "1,5 milyon" | fixed | TestBughuntAP7 |
| IV-1/IN-1 | internal/interview Generate, internal/insights GeneratePlan, internal/apply Regenerate | STATE | "Regenerate" replayed the cached reply while deleting answers or progress | fixed | TestBughuntIV1, IN1; llm.Task.Fresh |
| IV-2 | internal/interview/interview.go | CONC | An answer saved during regeneration landed on a different question | fixed | TestBughuntIV2; question IDs carry the revision |
| IV-3 | internal/interview/interview.go numbersIn | BND | "12000" and "12.000" were different numbers | fixed | TestBughuntIV3 |
| R2-a | internal/typst, services/apply.go, IMAP UID handling, MIME limits | SEC | Markup injection, path traversal, UID and size handling | rejected | Read only, no defect found |
| FE-2 | frontend inbox/FieldsEditor.tsx Row | STATE | A component defined in render remounted every input on a refresh: focus and typed text lost | fixed | Browser check (no frontend test runner in the repo) |
| FE-3 | frontend applications/LetterTab, CvTab, AnswersTab | STATE | The last edit was dropped on Back within the 0.7-0.8 s autosave delay, and by a regeneration of another section | fixed | Browser check |
| FE-4 | frontend inbox/useJobs.ts reload | STATE | A refresh kept only the first 200 rows and moved the selection to another job | fixed | Browser check: row 652 stays selected |
| FE-5 | frontend inbox/ExtractBar, MatchBar | STATE | A confirmed count from one filter started the paid run on another filter | fixed | Browser check |
| FE-6 | frontend inbox/InboxPage.tsx keydown | STATE | Inbox shortcuts hid or saved the job under an open dialog | fixed | Browser check |
| FE-7 | frontend inbox/InboxPage.tsx onAdded | STATE | A job added by URL lost its selection before the refetch | fixed | Read only |
| FE-8/10/11 | frontend JobDetail, TrackerPage, PackageScreen | CONC | A late reply of job A was shown on, or saved to, job B (tracking notes, interview questions, panel errors) | fixed | Browser check of TrackingBox and InterviewDialog; keyed by job id |
| FE-9 | frontend onboarding/Onboarding.tsx loadExample | STATE | "Load example" replaced an existing real profile without asking | fixed | Browser check |
| FE-12 | frontend tracker/TrackingBox.tsx | CONC | Text typed while a save was in flight was overwritten by the reload | fixed | Browser check |
| FE-13 | frontend profile/fields.tsx NumberInput | BND | 3.05 could not be typed: it became 35 | fixed | Browser check |
| FE-14 | frontend settings/ProviderForm.tsx | STATE | The connection test result of a new provider was never shown | fixed | Browser check |
| R3-a | frontend rendering of job and email text | SEC | XSS through descriptionHtml, links, email fields | rejected | HTML is sanitized in Go; everything else is rendered as text |
| CO-1 | internal/store/jobs.go ApplyFetch | STATE | Refreshing a company's board closed the Youthall jobs of the same employer | fixed | TestBughuntCO1 |
| CO-2 | internal/youthall/youthall.go | ERR | A maintenance page served with 200 in place of the sitemap closed every Youthall job for good | fixed | TestBughuntCO2 |
| CO-3 | internal/sources/feed.go keywordRegexp | BND | Keywords "c++", "c#" and ".net" matched nothing | fixed | TestBughuntCO3 |
| CO-4 | internal/collect/normalize.go CanonicalKey | BND | "C++ Developer" and "C# Developer" were merged into one job | fixed | TestBughuntCO4, CO4LegacyKey (old rows keep state), CO4Keys |
| CO-5/SR-2 | internal/collect/normalize.go ClassifyRemote, internal/sources/hackernews.go | BND | "Distributed Systems", "Remote Sensing" and "no remote" counted as remote work | fixed | TestBughuntCO5, CO5Remote, SR2 |
| CO-6 | internal/store/companies.go | STATE | A changed keyword or country filter had no effect while the board answered 304 | fixed | TestBughuntCO6 |
| SR-1 | internal/sources/kariyer.go | STATE | Postings over the detail cap were stored without a description and never completed | fixed | TestBughuntSR1 |
| SA-1 | internal/salary/salary.go Parse | BND | The first number of the text (years of experience, age, hours) was read as pay | fixed | TestBughuntSA1, SAKept |
| SA-2 | internal/salary/salary.go periodOf | BND | "yıllık izin" or "günlük yemek" turned monthly pay into yearly or daily | fixed | TestBughuntSA2 |
| MT-3 | internal/match/filters.go classNumRe | BND | "3. ve 4. sınıf" was read as 4th year only and filtered 3rd-year students out | fixed | TestBughuntMT3 |
| MT-4 | internal/match/filters.go checkGraduation | BND | "2027 ve sonrası" rejected 2028 graduates | fixed | TestBughuntMT4, MT4Bounds |
| MT-5 | internal/match/filters.go checkDeadline, internal/collect/normalize.go | BND | A date-only deadline expired at the start of its day | fixed | TestBughuntMT5 |
| AU-1 | internal/autopilot/autopilot.go afterRerank | ERR | A rejected API key made autopilot drop jobs for good that were never judged | fixed | TestBughuntAU1 |
| BK-1 | internal/backup/backup.go StageImport | STATE | Import after a pending reset: the next start ran the reset and discarded the import | fixed | TestBughuntBK1 |
| BK-2 | internal/backup/backup.go Export | BND | A file name with ":" or a backslash made the app refuse its own backup | fixed | TestBughuntBK2; the character is replaced in the archive |
| LM-1 | internal/llm/cli.go runOpenCode | BND | The prompt was a command line argument: long prompts failed to start | fixed | TestBughuntLM1; the prompt goes to stdin. Not run against a real OpenCode |
| PR-1/2/5 | internal/profile/importcv.go, validate.go | BND | One link without a scheme, a 100-point GPA or a "2022-05 to 2022" period blocked saving the whole CV import | fixed | TestBughuntPR1, PR2, PR2Scales, PR5 |
| PR-3 | internal/profile/importcv.go | BND | C, C++ and C# were duplicates of one skill | fixed | TestBughuntPR3 |
| PR-4 | internal/profile/importcv.go | CONTRACT | A project link that is not in the CV was imported | fixed | TestBughuntPR4 |
| DX-1 | internal/doctext/doctext.go decodeText | BND | A Windows-1254 text CV lost every Turkish letter | fixed | TestBughuntDX1, DX1Damaged |
| DX-2 | internal/doctext/doctext.go Docx | BND | Name and contact line in the Word page header were dropped | fixed | TestBughuntDX2 |
| PG-1 | internal/programs/detect.go | CONTRACT | A closed program was reported as open because of the "Başvur" button in the site header | fixed | TestBughuntPG1 |
| TR-1 | collect, pipeline, tracker | BND | Date-only deadlines were stored as 23:59:59 UTC, the next day in Turkey (side effect of MT-5) | fixed | TestBughuntR6cDateOnlyDeadlineDay; model.EndOfDay, migration 1221 |
| QU-1 | quality/duplicates.go | CONTRACT | C++ and C# postings flagged as duplicates | fixed | TestBughuntR6cCppCsharpDuplicate; textnorm.SignedKey |
| QU-2 | quality/quality.go | CONTRACT | Tuition benefits and fraud warnings flagged as suspicious | fixed | TestBughuntR6cTuitionBenefitSuspicious |
| ST-1 | store/filter.go | BND | City filter without Turkish letters matched nothing | fixed | TestBughuntR6cPlaceAsciiCity |
| ST-2 | store/filter.go | BND | Search for C++ or C# became the prefix c* | fixed | TestBughuntR6cSearchCpp |
| ST-3 | store insights, funnel, watchlist, salary | STATE | Merged duplicates still counted outside the inbox | fixed | TestBughuntR6cMergedStillCounted |
| ST-4 | store/quality.go MergeJobs | STATE | Merging away a job with notes or a next action hid them; the saved state was lost | fixed | TestBughuntR6cMergeHidesNotes |
| IN-2 | insights/skills.go clean | BND | Suffix cut by bytes broke upper-case Turkish skills | fixed | TestBughuntR6cUpperTurkishSuffix |
| SR-3 | sources/kariyerkapisi.go | STATE | The second fetch overwrote the call text with the summary | fixed | TestBughuntR6bKKSecondRunKeepsCallText |
| SR-4 | kariyer, secretcv, iskur, kariyerkapisi | ERR | A posting whose detail request failed never got a description | fixed | TestBughuntR6bFailedDetailIsRetried (Kariyer.net; the others by the same code); Request.Thin |
| SR-5 | sources/lever.go | CONTRACT | per-year-salary read as monthly pay | fixed | TestBughuntR6bLeverSalaryInterval |
| SR-6 | sources/decl_fetch.go | STATE | Paging stopped when two queries shared a page | fixed | TestBughuntR6bDeclOverlappingQueryPaging |
| SR-7 | sources/hackernews.go | CONTRACT | 'not hiring interns' marked as an internship | fixed | TestBughuntR6bHNNoInterns |
| SR-8 | sources/feed.go | BND | Salary rounded to whole thousands | fixed | TestBughuntR6bSalaryTextRounding |
| PG-2 | programs/estimate.go | BND | An open-only window vanished after one day; a window known only for next year was not shown | fixed | TestBughuntR6bOpenOnlyWindowStaysOpen, TestBughuntR6bOnlyNextYearKnown |
| PG-3 | programs/check.go | ERR | A failed 'applications open' notice was never retried | fixed | TestBughuntR6bFailedOpenNoticeIsRetried |
| EM-11 | emailimport/response.go | CONTRACT | 'couldn't be happier to extend an offer' read as a rejection (regression of round 2) | fixed | TestBughuntR6ANegatedIdiom |
| EM-12 | emailimport/response.go | CONTRACT | Invitations with a time question, and mail about a Fraud Analyst job, dropped as boilerplate (regression) | fixed | TestBughuntR6AConditionalInvite, TestBughuntR6AFraudAnalyst |
| EM-13 | emailimport/mime.go | BND | Quoted encoded sender name not decoded (regression) | fixed | TestBughuntR6AQuotedEncodedName |
| MT-6 | match/engine.go | STATE | A provider error during a forced re-score erased existing scores (regression of round 1) | fixed | TestBughuntR6AForceKeepsScores |
| MT-7 | match/filters.go | BND | A graduation window with both ends in words let everyone pass (regression) | fixed | TestBughuntR6AGradWindow |
| SA-3 | salary/salary.go | CONTRACT | Payment rhythm or an allowance taken for the salary (regression of round 4) | fixed | TestBughuntR6APeriod, TestBughuntR6AMealAllowance |
| AP-9 | apply/validate.go | CONTRACT | '10 binden fazla' and the own link without scheme flagged as invented numbers (regression) | fixed | TestBughuntR6ABinSuffix, TestBughuntR6ALinkWithoutScheme |
| FE-15 | TrackingBox.tsx | STATE | A stale tracking box overwrote newer notes, contact and deadline | fixed | browser check: only edited fields are written |
| FE-16 | InboxPage.tsx | STATE | 'Fits me' used the profile read at mount | fixed | browser check |
| FE-17 | ProgramDetail.tsx | BND | Program dates stored under the current year | fixed | browser check |
| FE-18 | TranslateDialog.tsx | CONC | Language changed while proposing: labels saved into the wrong language | fixed | browser check |
| FE-19 | ProfilePage.tsx | STATE | YAML that does not parse was discarded on a tab change | fixed | browser check |
| FE-20 | PlansTab.tsx | CONC | A slower older plan replaced the newer one | fixed | browser check |
| FE-21 | ProgramDetail.tsx | STATE | Track erased unsaved dates | fixed | browser check |
| FE-22 | DateFields.tsx | STATE | Clearing one part of a date kept the old value | fixed | browser check |
| R6-a | ProfilePage.tsx afterSave | CONC | Text typed while Save runs is overwritten | rejected | only with an artificial 400 ms save; the real one is a local file write |
| AU-2 | autopilot.go, pipeline.go | ERR | A rejected provider key skipped every waiting posting for good | fixed | zz_bughunt_r7b_test.go (autopilot); extraction_provider_failed, migration 1222 |
| AU-3 | autopilot.go | STATE | Extractions still in the queue counted as timed out after a restart | fixed | zz_bughunt_r7b_test.go (autopilot) |
| AU-4 | autopilot.go | STATE | Quitting during a rerank refunded calls that the next start repeats | fixed | TestBughuntR7BQuitRefundsResumedCalls |
| AU-5 | today.go, digest.go, store | STATE | Merged duplicates still counted in Today, the digest, scoring and extraction (class of ST-3) | fixed | zz_bughunt_r7b_test.go |
| EM-14 | services/email.go | STATE | An old rejection closed a newer application to the same company | fixed | zz_bughunt_r7b_test.go (services); ResponseTarget.AppliedAt |
| EM-15 | emailimport/response.go | CONTRACT | 'not able at this time to extend you an offer' read as an offer (regression of round 6) | fixed | TestBughuntR7ANegatedOffer |
| EM-16 | emailimport/response.go | CONTRACT | Acknowledgements with an 'if your profile matches' invitation read as an interview | fixed | TestBughuntR7AInviteThenCondition, TestBughuntR7ATimeCondition |
| EM-17 | emailimport/response.go | CONTRACT | Mail about other fraud-related jobs dropped as a warning | fixed | TestBughuntR7AFraudJobs |
| EM-18 | services/email.go | CONC | Position of the old mailbox saved over a mailbox chosen during the check | fixed | zz_bughunt_r7b_test.go (services) |
| EM-19 | services/email.go | ERR | Unreadable files left out without a word (dropped and picked files) | fixed | zz_bughunt_r7b_test.go (services) |
| SV-7 | services/sources.go, onboarding.go | ERR | A fetch in which every source failed counted as a full fetch | fixed | zz_bughunt_r7b_test.go (services) |
| SV-8 | services/sources_manage.go | STATE | The same board name on another platform replaced the first company | fixed | zz_bughunt_r7b_test.go (services) |
| SV-9 | services/remind.go | ERR | The tray count froze when a notification failed | fixed | read only |
| RM-1 | remind/remind.go | BND | A held back reminder announced '1 day left' on the last day | fixed | TestBughuntR7BLastDaySaysOneDayLeft |
| ST-7 | store/savedsearch.go | STATE | Postings of a running fetch never got the 'new' badge of a view | fixed | zz_bughunt_r7b_test.go (store); last_viewed_id |
| ST-8 | store/filter.go | BND | C++ in a company name or next to / and , not found; a lone + hid everything | fixed | zz_bughunt_r7a_test.go (store) |
| SA-4 | salary/salary.go | CONTRACT | Pay read with the wrong period or replaced by a bonus (regression of round 6) | fixed | TestBughuntR7A (table) |
| QU-3 | quality/quality.go | CONTRACT | Fees that are asked for passed as harmless (regression of round 6) | fixed | TestBughuntR7AFeeIsAsked, TestBughuntR7AFeeIsNotAsked |
| PG-4 | programs/estimate.go | BND | An open-only window from last winter hid the next one (regression of round 6) | fixed | zz_bughunt_r7a_test.go (programs) |
| SR-9 | sources/hackernews.go | CONTRACT | 'not remote, interns welcome' lost its internship mark | fixed | zz_bughunt_r7a_test.go (sources) |
| FE-23 | AddCompanyDialog.tsx, collect.go | BND | Testing a board without postings blanked the whole app (null list) | fixed | TestBughuntR7ProbeEmptyBoard, browser check |
| FE-24 | Onboarding.tsx | ERR | A failed provider test was hidden and the provider looked ready | fixed | browser check |
| FE-25 | Onboarding.tsx, ImportDialog.tsx | STATE | Continue dropped the reviewed CV proposal | fixed | browser check |
| FE-26 | InboxPage.tsx, App.tsx | STATE | A saved view switched 'Fits me' off for the session; a deleted view kept its filter | fixed | browser check |
| FE-27 | CommandPalette.tsx | CONC | Enter opened a job of an earlier query | fixed | browser check |
| FE-28 | EmailImportDialog.tsx | ERR | Files over the limit left out without a word | fixed | browser check |
| FE-29 | AddUrlDialog.tsx | CONC | A cancelled address took over the reopened dialog | fixed | browser check |
| FE-30 | QualityPanel.tsx | STATE | Hiding a duplicate copy changed nothing on screen | fixed | browser check |
| FE-31 | SettingsPage, TypstSection, dialog, InboxPage, DateFields | STATE | Small ones: a provider test closed another form, a checkbox wiped the typed path, Escape closed two layers, Enter on a chip opened the job page, clearing the day lost the time | fixed | browser check |
| FE-32 | AddCompanyDialog.tsx | CONTRACT | A company added during a fetch is fetched only in the next one; the message disappears at once | open (low) | browser check |
| AU-6 | internal/autopilot | STATE | Regression of AU-2: a refused key or an outage was asked again every 30 s and used up the daily limit | fixed | zz_bughunt_r8a_test.go |
| PT-7 | internal/pdftext viaGo | BND | Regression of PT-6: a space before commas and a double space before dates in PDFs without glyph widths (every Typst CV, only where pdftotext is absent) | fixed | TestBughuntPT7, TestRenderAndExtract with typst and no pdftotext |
| EM-20 | response.go declines | BND | 'won't be able to offer you' and 'not been selected for an interview' read as offer or interview | fixed | zz_bughunt_r8a_test.go |
| EM-21 | response.go | BND | An invitation with 'if you cannot make it, we can offer another slot' read as a rejection | fixed | zz_bughunt_r8a_test.go |
| EM-22 | response.go | BND | Acknowledgements announcing a possible interview read as an invitation, and conditional invitations dropped | fixed | zz_bughunt_r8a_test.go |
| EM-23 | response.go fraudContext | BND | Replies about payment fraud jobs dropped as fraud notices | fixed | zz_bughunt_r8a_test.go |
| QU-4 | quality.go asks | BND | Fraud notices listing several fees were flagged; a fee paid to the company account was not | fixed | zz_bughunt_r8a_test.go |
| SA-5 | salary.go | BND | Perk amounts taken as the salary, and a perk's period applied to the salary | fixed | zz_bughunt_r8a_test.go |
| SV-10 | services/onboarding.go | ERR | All sources failing ended the wizard as done when scoring was on | fixed | zz_bughunt_r8a_test.go |
| SV-11 | services/email.go CheckIMAP | CONC | The position of the old mailbox was saved for a newly saved one (class of the CheckResponses guard) | fixed | zz_bughunt_r8a_test.go |
| SV-12 | services/sources_manage.go AddCompany | CONTRACT | The same board could be added twice under two names | fixed | zz_bughunt_r8a_test.go |
| SR-10 | hackernews.go | BND | 'not able to hire interns' marked a senior job as an internship | fixed | zz_bughunt_r8a_test.go |
| AP-10 | apply/answers.go | BND | Answer bank matched keywords inside other words and offered past-tense or negated answers | fixed | zz_bughunt_r8b_test.go |
| AP-11 | apply/answers.go | CONTRACT | The model could fill answers that were not asked of it | fixed | zz_bughunt_r8b_test.go |
| AP-12 | apply/engine.go SetStatus | STATE | Moving a package back demoted a job that was not marked by the package | fixed | zz_bughunt_r8b_test.go |
| ST-9 | store ApplyFetch, ExpireStale, CloseJobByURL | STATE | A kept job was closed while a merged copy was still open | fixed | zz_bughunt_r8b_test.go |
| PF-1 | profile/facts.go | BND | A graduation year without a month ended the studies on 1 January | fixed | zz_bughunt_r8b_test.go |
| AP-13 | apply MatchVersion | STATE | Editing the summary or home country does not mark packages stale | open | a fix re-scores everything once; product decision |
| PF-2 | profile normBullets | STATE | The ID of a deleted last bullet is used again | fixed in round 81 | the IDs of what was deleted are kept in `profile.ids` |
| FE-33 | PackageScreen | STATE | Save PDF or Show folder right after typing used the text before the edit | fixed | browser harness R1 |
| FE-34 | PackageScreen | STATE | Leaving the screen while generating lost the progress and allowed a second paid run | fixed | browser harness R2, S5 |
| FE-35 | InboxPage | ERR | A failed state change was only written to the console | fixed | browser harness X2 |
| FE-36 | InterviewDialog, StrengthenDialog | STATE | Typed answers were lost on Escape or while another answer was being saved | fixed | browser harness U1, U2, T5 |
| FE-37 | ProfilePage | STATE | Load example replaced unsaved edits without asking | fixed | browser harness T2 |
| FE-38 | JobDetail | STATE | A job that failed to load showed the previous job; scoring errors appeared on another job | fixed | browser harness S1, S2 |
| FE-39 | DataSection | ERR | Restore errors were hidden behind the dialog; a staged import or reset was not shown after returning | fixed | browser harness W1, W3 |
| FE-40 | MatchSettings | BND | The number fields could not be cleared while typing | fixed | browser harness T4 |
| FE-41 | App.tsx | STATE | Insights 'Go to inbox' kept the filter of a saved view | fixed | browser harness X1 |
| FE-42 | YAML tab, deadline editor, mailto links, LinkedIn text | STATE | Save disabled on the YAML tab after a form edit; deadline editor uses the UTC day; mailto links do nothing; LinkedIn text lost on tab change | open | low |
| BR-1 | backup StageImport, ApplyPending | ERR | An import interrupted while unpacking looked staged and replaced the live database with a truncated one; the app no longer started | fixed | zz_bughunt_r9b_test.go |
| BK-R9-2 | backup ApplyPending | ERR | A restore failing after the database swap was never finished (old profile and files next to the restored database) | fixed | zz_bughunt_r9b_test.go |
| ST-10 | store ApplyFetch, UpsertJobs | STATE | A retitled posting became a new job; the saved or applied one was closed | fixed | zz_bughunt_r9b_test.go |
| ST-11 | store ListTracked, CompanyTransitions | STATE | Merged copies still on the tracker (and in reminders, Today, calendar) and on the company card (class of ST-3) | fixed | zz_bughunt_r9b_test.go |
| ST-12 | store UpsertJobs, MergeJobs, UnmergeJob, QualityJobs | STATE | Missed siblings of ST-9: a job kept open by its copy was not reopened, not closed after unmerge, or flagged stale | fixed | zz_bughunt_r9a_test.go, zz_bughunt_r9b_test.go |
| ST-13 | store filter.go | BND | The place filter matched inside words: Van listed Vancouver, Kars listed Karsiyaka | fixed | zz_bughunt_r9c_test.go |
| ST-14 | store savedsearch, match, extraction | CONTRACT | Saved view counts and batch runs ignored the profile's home country that the list uses | fixed | zz_bughunt_r9c_test.go |
| MN-1 | main.go | STATE | Resetting the database switched an English user to Turkish | fixed | zz_bughunt_r9b_test.go |
| AU-7 | match rerank, autopilot | ERR | AU-1 did not cover real HTTP errors: 401, 402 and 503 dropped ready postings for good and used the daily scoring limit | fixed | zz_bughunt_r9a_test.go, zz_bughunt_r9c_test.go |
| AU-8 | autopilot extract | STATE | Regression of AU-6: the single probe was always the same posting, so one bad posting blocked all | fixed | zz_bughunt_r9a_test.go |
| LM-2 | llm TestConnection | CONTRACT | The connection test failed for models that reason before answering (16 tokens) | fixed | zz_bughunt_r9c_test.go (simulated reply) |
| LM-3 | services ClearAPIKey, llm Manager.get | CONC | A cleared key could stay in use until restart | fixed | zz_bughunt_r9c_test.go |
| LM-4 | llm ExtractJSON | BND | A JSON draft in a leading think block hid the real answer | fixed | zz_bughunt_r9c_test.go (simulated reply) |
| PG-5 | programs Reminders, notifyOpen | STATE | The second season of a tracked program was never announced; one opening over New Year was announced twice | fixed | zz_bughunt_r9c_test.go |
| IQ-1 | interview Engine | CONC | Generating questions for one job blocked saving answers of every other job | fixed | zz_bughunt_r9c_test.go |
| IS-1 | insights skills.go | BND | A profile alias over two built-in groups broke both; commas in brackets split a skill | fixed | zz_bughunt_r9c_test.go |
| SR-11 | sources secretcv.go | ERR | Every listing page answering 404 counted as a successful empty fetch | fixed | zz_bughunt_r9c_test.go |
| EM-24 | emailimport response.go | BND | Regressions of round 8: acknowledgements with 'candidates who have not been selected', fraud notices, conditional invitations, declined perks, 'extend this offer' | fixed | zz_bughunt_r9a_test.go |
| EM-25 | emailimport mime.go | BND | Bodies, headers and pasted files with 8-bit letters and no charset gave invalid UTF-8 (found by fuzzing) | fixed | TestBughuntR9DBodyWithoutCharset |
| QU-5 | quality.go | BND | Regressions of round 8: a real fee hidden by the next clause; a salary account flagged | fixed | zz_bughunt_r9a_test.go |
| SA-6 | salary.go | BND | Regression of round 8: the pay period lost when a perk word followed the amount | fixed | zz_bughunt_r9a_test.go |
| AP-14 | apply answers.go | BND | Regression of round 8: common availability and salary wordings and licence names not recognised | fixed | zz_bughunt_r9a_test.go |
| SR-12 | hackernews.go | BND | Regression of round 8: 'No experience needed - interns encouraged' lost the internship mark | fixed | zz_bughunt_r9a_test.go |
| PT-8 | pdftext | BND | Regression of PT-7: '.NET' glued to the word before it | fixed | zz_bughunt_r9a_test.go |
| FE-43 | PackageScreen | STATE | Missed sibling of FE-34: a running rewrite was lost on leaving the screen, and old text could be saved over it | fixed | reading; FE-34 harness cases still pass |
| FE-44 | StrengthenDialog | STATE | Regression of FE-36: kept answers could be applied to another profile variant or to deleted bullets | fixed | reading |
| FE-45 | InterviewDialog | BND | Regression of FE-36: an answer over 4000 characters stayed 'unsaved' forever | fixed | reading |
| FE-46 | SourcesPage, ProfilePage, InterviewDialog | CONTRACT | window.confirm has no handler in the macOS webview and answers no: removing a company, deleting a variant, regenerating or deleting interview prep did nothing | fixed | scratch browser harness, case V1; Wails 3.1.0 source; not run on a Mac |
| FE-47 | ExtractBar, MatchBar | STATE | Remaining race of FE-5: the paid-run confirmation could show the count of another filter | fixed | scratch browser harness, case U7 |
| FE-48 | MatchBar | STATE | Matching stayed disabled after the profile was created, until a restart | fixed | scratch browser harness, case U2 |
| FE-49 | CompanyDialog | STATE | Missed sibling of FE-36: typed company notes lost on Escape | fixed | scratch browser harness, case U3 |
| FE-50 | InboxPage | STATE | A job added by URL that a filter hides was replaced on screen by another job | fixed | scratch browser harness, case U4 |
| FE-51 | EmailImportDialog, programs AddDialog | STATE | Missed siblings of FE-29: a cancelled request filled or closed the reopened dialog | fixed | scratch browser harness, case U5, U6 |
| FE-52 | useJobs | STATE | The list stopped at 200 rows when a refresh discarded the next page | fixed | scratch browser harness, case U12 |
| FE-53 | TableView, TodayPage, ProgramDetail, InboxPage | BND | Turkish names sorted after Z; raw source ids; last check on the UTC day; Enter on a summary opened the posting | fixed | scratch browser harness, case U8-U11 |
| SV-13 | watchlist, company card, notes, interview | CONTRACT | Following or taking notes on an employer from a platform posting applied to every employer of that platform (migration 1231) | fixed | zz_bughunt_r10b_test.go, zz_bughunt_r10d_test.go |
| IM-1 | profile importcv.go | STATE | After a promotion a re-imported CV put bullets into the wrong job or skipped the new one | fixed | zz_bughunt_r10b_test.go |
| IM-2 | profile importcv.go | BND | A bullet saying 5 was accepted for a CV that says 15 | fixed | zz_bughunt_r10b_test.go |
| SR-13 | greenhouse, ashby, workable, recruitee, smartrecruiters | ERR | A 200 answer without a list of postings closed every job of the board (class of CO-2) | fixed | zz_bughunt_r10b_test.go |
| SR-14 | smartrecruiters.go | ERR | An empty page before the total was accepted; one posting taken down failed the whole board | fixed | zz_bughunt_r10b_test.go |
| SR-15 | decl_fetch.go rssItems | BND | Feeds with a byte order mark or a Turkish charset could not be read | fixed | zz_bughunt_r10d_test.go |
| WF-9 | webfetch FetchPage | BND | Pages that are not UTF-8 were stored with unreadable Turkish letters | fixed | zz_bughunt_r10d_test.go |
| ST-15 | store MarkNotified | STATE | Follow-up and program reminders were sent again after 60 days | fixed | zz_bughunt_r10b_test.go |
| YH-1 | youthall.go | STATE | After one failed refresh a removed Youthall posting was never closed | fixed | zz_bughunt_r10b_test.go |
| ST-16 | store upsertJob | STATE | A feed copy replaced the text and links of the employer's own posting | fixed | zz_bughunt_r10b_test.go |
| CO-7 | collect normalize.go | BND | Postings of different employers on ISKUR with the same title became one job | fixed | zz_bughunt_r10b_test.go |
| CO-8 | collect collect.go | CONC | A filter changed during a fetch was ignored until the board changed; quitting marked sources as failing | fixed | zz_bughunt_r10b_test.go |
| CO-9 | collect normalize.go | BND | Table cells glued together; 'Contract Manager' stored as contract work; city and country from different places; Turkish city names without their dotted I | fixed | zz_bughunt_r10b_test.go |
| SV-14 | services, variants.go | CONTRACT | Turkish texts in the English UI | fixed | zz_bughunt_r10b_test.go |
| ST-17 | store followRetitle | STATE | Regressions of ST-10: a retitled posting kept the analysis, score and city of the old one; not followed after a repost | fixed | zz_bughunt_r10a_test.go |
| BR-3 | backup ApplyPending | ERR | Regression of BR-2: with a locked database, profile and packages were replaced first | fixed | zz_bughunt_r10a_test.go |
| EM-26 | emailimport response.go | BND | Regression of EM-24: common rejections missed, one read as an interview | fixed | zz_bughunt_r10a_test.go |
| SA-7 | salary.go | BND | Regression of SA-6: a sign-on bonus before the salary was read as the salary | fixed | zz_bughunt_r10a_test.go |
| SR-16 | hackernews.go | BND | Regression of SR-12: 'We don't need interns' marked as internship | fixed | zz_bughunt_r10a_test.go |
| QU-6 | quality.go | BND | Regression of QU-5: 'fee not required' flagged | fixed | zz_bughunt_r10a_test.go |
| AU-9 | autopilot rerank | STATE | Regression of AU-7: a posting whose scoring always times out was retried without limit | fixed | zz_bughunt_r10a_test.go |
| PG-6 | programs Reminders | STATE | Regression of PG-5: a program that opened early was announced twice | fixed | zz_bughunt_r10a_test.go |
| FE-54 | InboxPage | STATE | The inbox kept the old state of a job changed on the tracker; pressing s then removed the applied mark | fixed | scratch browser harness, case A4 |
| FE-55 | InboxPage, App | STATE | After a jump to one job the wide filter stayed while "Fits me" looked on (partly a regression of FE-50) | fixed | scratch browser harness, case A11, A13 |
| FE-56 | PackageScreen | STATE | "Create package" stayed disabled after the profile was filled in; the stale notice did not appear | fixed | scratch browser harness, case A2 |
| FE-57 | EmailImportDialog | STATE | Regression of FE-51: jobs of a mailbox check were lost when the dialog was closed during it | fixed | scratch browser harness, case A7 |
| FE-58 | ExportTab | CONC | A running paid suggestion could be started twice | fixed | scratch browser harness, case A3 |
| FE-59 | SettingsPage, AutopilotSection | STATE | Usage and cost stood still from app start | fixed | scratch browser harness, case A1 |
| FE-60 | App, ProfilePage | STATE | The wizard dropped unsaved profile edits; a CV proposal of one variant was applied to another; match settings were lost on a section change; deleting the active variant always failed | fixed | scratch browser harness, case A5, A6, A8, A10 |
| FE-61 | Onboarding | STATE | Preferences picked in the wizard were lost on Back | fixed | scratch browser harness, case A9 |
| MN-2 | main.go | CONC | On Windows a second start while the app sat in the tray ran a second copy: double fetches, spending and reminders | fixed | zz_bughunt_r11d_test.go; two real processes on Linux with the lock switched on; not run on Windows |
| ST-18 | store UpsertJobs, ApplyFetch | STATE | A job stayed open for ever when its posting was renamed to another known job, or when a second board that listed it dropped it | fixed | zz_bughunt_r11d_test.go |
| SV-15 | watchlist, notes, company filter | CONTRACT | SV-13 was incomplete: jobs added by link or e-mail and boards whose slug differs from the name were other employers; the company filter showed a platform as one employer (migration 1232) | fixed | zz_bughunt_r11a_test.go, zz_bughunt_r11d_test.go |
| CO-10 | collect normalize.go | STATE | Regression of CO-7: on an existing database the applied state moved to another employer's ISKUR posting | fixed | zz_bughunt_r11d_test.go |
| CO-11 | collect collect.go | CONC | CO-8 was incomplete: a filter changed while the source waited in the queue was lost | fixed | zz_bughunt_r11a_test.go |
| CO-12 | collect normalize.go | BND | Regression of CO-9: "Engineer, Contract" stored as full time | fixed | zz_bughunt_r11a_test.go |
| ST-19 | store followRetitle | STATE | A retitled posting kept the old extracted deadline; regression of ST-17: C++ postings lost their analysis | fixed | zz_bughunt_r11a_test.go |
| EM-27 | emailimport response.go | BND | Regressions of EM-26: an acknowledgement and an offer without a company car were read as rejections | fixed | zz_bughunt_r11a_test.go |
| QU-7 | quality.go | BND | Regression of QU-6: a fee was not flagged when the company pays something else | fixed | zz_bughunt_r11a_test.go |
| IM-3 | profile importcv.go | BND | The same role in two years was one job; a job with a less precise date was added twice (regression of IM-1) | fixed | zz_bughunt_r11a_test.go |
| WF-10 | webfetch toUTF8 | BND | Regression of WF-9: one broken byte garbled a whole UTF-8 page | fixed | zz_bughunt_r11a_test.go |
| SA-8 | salary.go | BND | "Sign-on bonus: 5,000. Salary: 90,000" read as 5,000 | fixed | zz_bughunt_r11a_test.go |
| LM-5 | llm FaultOf | ERR | An empty balance or bad key answered with HTTP 400 was blamed on the postings: the autopilot dropped all of them for good | fixed | zz_bughunt_r11b_test.go |
| AP-15 | apply SaveCV | STATE | One CV edit after a variant switch deleted the other bullets of the package | fixed | zz_bughunt_r11b_test.go |
| AP-16 | apply validate.go, engine.go, cvdata.go | BND | "team of three" flagged as invented for a Turkish profile; a translated skill reported missing; raw certification dates | fixed | zz_bughunt_r11b_test.go |
| PF-3 | profile facts.go, stage.go | BND | A graduate with a class year stayed a student for ever; a student without a start date was described as graduated | fixed | zz_bughunt_r11b_test.go |
| SR-17 | kariyer, remotive, himalayas, arbeitnow, hackernews | ERR | A 200 answer without a list counted as a good empty fetch (class of SR-13); titles cut inside a letter | fixed | zz_bughunt_r11b_test.go |
| SV-16 | apply, services, autopilot, profile | CONTRACT | More Turkish texts in the English UI | fixed | zz_bughunt_r11b_test.go |
| SR-18 | smartrecruiters | ERR | Regression of SR-14: when every detail page answered 404 the board counted as empty and its jobs closed | fixed | zz_bughunt_r12d_test.go |
| LM-6 | llm FaultOf | ERR | Regression of LM-5: any 413/422 naming billing or quota counted as a refused account and stopped the whole run | fixed | zz_bughunt_r12a_test.go |
| ST-20 | store followRetitle | STATE | Regression of ST-19: a retitle cleared the deadline the source had stated | fixed | zz_bughunt_r12a_test.go |
| SV-17 | migration 1232 | STATE | Regression of SV-15: notes of one employer were lost or duplicated when its slugs were joined | fixed | zz_bughunt_r12a_test.go |
| SV-18 | store ListJobs company filter | CONTRACT | Regression of SV-15: the filter also matched another employer's slug | fixed | zz_bughunt_r12a_test.go |
| AP-17 | apply SaveCV | STATE | Regression of AP-15: the edited mark of a bullet was lost on the second save under another variant | fixed | zz_bughunt_r12a_test.go |
| EM-28 | emailimport response.go | BND | EM-27 was incomplete: offers that decline one perk read as rejections | fixed | zz_bughunt_r12a_test.go |
| SA-9 | salary.go | BND | SA-8 was incomplete: sign-on bonus with "of", "up to", a range or no separator read as the pay | fixed | zz_bughunt_r12a_test.go |
| PF-4 | profile facts.go | BND | PF-3 was incomplete: undated education entries and class years | fixed | zz_bughunt_r12a_test.go |
| CO-13 | collect normalize.go | BND | CO-12 was incomplete: other contract forms in titles | fixed | zz_bughunt_r12a_test.go |
| QU-8 | quality.go | BND | Regression of QU-7: a fee was missed when a later clause names the company | fixed | zz_bughunt_r12a_test.go |
| WF-11 | webfetch jsonld.go | BND | JSON numbers lost their trailing zeros: pay of 45000 became 45, ids 1200 and 12 became one | fixed | zz_bughunt_r12b_test.go |
| WF-12 | webfetch jsonld.go | BND | baseSalary with one amount was lost; YEAR was read as monthly pay | fixed | zz_bughunt_r12b_test.go |
| WF-13 | webfetch LDTime | BND | Dates without seconds, with +0300 or with a space were dropped, and with them the deadline | fixed | zz_bughunt_r12b_test.go |
| PL-4 | pipeline manual.go, emailadd.go | STATE | Adding a link again whose job was merged away opened the hidden copy; work on it showed up nowhere | fixed | zz_bughunt_r12b_test.go |
| ST-21 | store followRetitle | STATE | An opening published twice lost its job, state and notes when it was renamed | fixed | zz_bughunt_r12b_test.go |
| ST-22 | store followRetitle | STATE | A rename deleted requirement fields the user had corrected and blocked them for later extractions | fixed | zz_bughunt_r12b_test.go |
| ST-23 | store TouchCompany | STATE | A job first seen on a feed was flagged stale while its own board answered 304 | fixed | zz_bughunt_r12b_test.go |
| ST-24 | store UnmergeJob | STATE | Undoing a merge could bring back a job no board lists as open | fixed | zz_bughunt_r12b_test.go |
| SA-10 | salary.go | BND | Weekly pay was read as monthly pay | fixed | zz_bughunt_r12b_test.go, zz_bughunt_r12d_test.go |
| SA-11 | salary.go | BND | "52 500 EUR" with a space was read as a range from 52 to 500 | fixed | zz_bughunt_r12b_test.go, zz_bughunt_r12d_test.go |
| IM-4 | profile importcv.go | BND | Licence dates the wrong way round blocked the whole CV import | fixed | zz_bughunt_r12b_test.go |
| FE-62 | InboxPage | STATE | A jump out of a saved view put the view's filter into the plain inbox | fixed | scratch browser harness, case B1, C1 |
| FE-63 | InboxPage | STATE | The sort and score boxes did not end a jump: the old filter came back over them | fixed | scratch browser harness, case B2 |
| FE-64 | MatchSettings | STATE | The provider list was stale after a change in Settings | fixed | scratch browser harness, case B4 |
| FE-65 | InboxPage | STATE | A job opened from another screen was replaced by the first of the list when it is not among the first 200, or when the list was still loading | fixed | scratch browser harness, case B5, D4 |
| FE-66 | SourcesPage, JobDetail | STATE | Watchlist, Follow button and programme badge were stale after a change elsewhere | fixed | scratch browser harness, case B3 |
| FE-67 | TrackerPage | ERR | The error of a failed move vanished at once | fixed | scratch browser harness, case B6 |
| FE-68 | InterviewDialog | STATE | Practice answers were lost when another job was opened | fixed | scratch browser harness, case B7 |
| FE-69 | ProfilePage | STATE | "Load example" on the YAML tab did not show the example | fixed | scratch browser harness, case B9, D2 |
| FE-70 | TrackingBox | CONTRACT | In the side panel the date fields lay over the contact field and squeezed the next step to a few letters | fixed | real app in server mode, screenshot |
| SV-19 | store ListJobs company filter | CONTRACT | Regression of SV-18: saved views holding a board slug that differs from the employer name were empty | fixed | zz_bughunt_r13a_test.go |
| EM-29 | emailimport response.go | BND | EM-28 was incomplete: rejections worded as a declined offer or interview were missed | fixed | zz_bughunt_r13a_test.go |
| EM-30 | emailimport response.go | BND | Regression of EM-28: an invitation naming a limit ("unable to offer other slots") read as a rejection | fixed | zz_bughunt_r13a_test.go |
| QU-9 | quality.go | BND | Regression of QU-8: "no fee is asked" after a paid fee hid the fee | fixed | zz_bughunt_r13a_test.go |
| WF-14 | webfetch rawjob.go | BND | Regression of WF-13: a JSON-LD deadline at midnight or 23:59 UTC landed on the wrong day | fixed | zz_bughunt_r13a_test.go |
| SA-12 | migration 1233 | STATE | Pay stored before SA-9 to SA-11 kept its wrong figures | fixed | zz_bughunt_r13a_test.go |
| WF-15 | webfetch jsonld.go | BND | Regression of WF-12: pay text without any digit was stored as the salary | fixed | zz_bughunt_r13a_test.go |
| CO-14 | collect normalize.go | BND | Regression of CO-13: "Contract / Procurement" titles read as contract work | fixed | zz_bughunt_r13a_test.go |
| SA-13 | salary.go | BND | SA-10 was incomplete: p/w, pw and "a week" read as monthly pay | fixed | zz_bughunt_r13a_test.go |
| SA-14 | i18n labels | CONTRACT | Weekly pay had no unit label in the UI | fixed | zz_bughunt_r13a_test.go, tsc |
| ST-25 | store followRetitle | STATE | Regression of ST-21: the rename could go to the hidden copy instead of the applied one | fixed | zz_bughunt_r13a_test.go |
| ST-26 | store followRetitle | STATE | A rename kept the pay read from the old text | fixed | zz_bughunt_r13a_test.go |
| PL-5 | pipeline manual.go, emailadd.go | STATE | Regression of PL-4: the extraction was queued for the merged copy, not the kept job | fixed | zz_bughunt_r13a_test.go |
| CO-15 | collect fetchOne | ERR | A board whose postings all lost their title or link (renamed field) counted as empty: every job of the company closed, source green | fixed | zz_bughunt_r13b_test.go |
| SR-19 | secretcv, iskur, kariyerkapisi | CONTRACT | Detail slots were given to postings whose employer or city matched the keyword; the collector dropped them on every run and real matches never arrived | fixed | zz_bughunt_r13b_test.go (SecretCV run, the other two by the same change) |
| SR-20 | secretcv, iskur, weworkremotely, declarative rss | ERR | A maintenance page with status 200 counted as a good empty fetch | fixed | zz_bughunt_r13b_test.go |
| SR-21 | smartrecruiters | CONC | List pages were read minutes apart: a posting taken down in between hid another one, whose job was closed | fixed | zz_bughunt_r13b_test.go |
| MT-8 | match RunExclusive | CONC | Stop had no effect on a scoring run started by the autopilot | fixed | zz_bughunt_r13b_test.go |
| AU-10 | autopilot | STATE | AU-5 was incomplete: copies merged while in the funnel were scored and announced | fixed | zz_bughunt_r13b_test.go |
| RM-2 | remind TodayCount | BND | Every application without an answer counted as a reminder "today" for ever | fixed | zz_bughunt_r13b_test.go |
| ST-27 | store Open, backup | BND | A data folder containing # or % opened another file or none | fixed | zz_bughunt_r13b_test.go |
| FE-71 | ProgramDetail | CONTRACT | The year select of the closing date lay outside the panel | fixed | real app in server mode at 960 px, layout audit |
| FE-72 | SourceRow | CONTRACT | Settings and "Fetch now" were off screen in narrow windows | fixed | real app in server mode at 960 px, layout audit |
| FE-73 | CvTab | CONTRACT | Move-down and delete buttons of a bullet were cut off in narrow windows | fixed | real app in server mode at 960 px, layout audit |
| FE-74 | profile Skills | CONTRACT | The aliases field shrank to 18 px in narrow windows | fixed | real app in server mode at 960 px, layout audit |
| FE-75 | Dialog | CONTRACT | A dialog taller than the window could not be scrolled: Save of the source settings was out of reach at 960x600 | fixed | real app in server mode at 960 px, layout audit |
| FE-76 | MatchBar | STATE | "Only what fits" showed the new threshold while the old one was applied | fixed | by reading |
| FE-77 | Sources, AddCompanyDialog, useJobs | ERR | Errors were shown with a raw "Error:" prefix and an old one stayed during a retry | fixed | by reading |
| EM-31 | emailimport response.go | BND | Regression of EM-30: a rejection that mentions the earlier interview or invitation read as a job offer | fixed | zz_bughunt_r14a_test.go |
| EM-32 | emailimport response.go | BND | Regression of EM-29: "we cannot offer interview feedback" in an acknowledgement read as a rejection | fixed | zz_bughunt_r14a_test.go |
| EM-33 | emailimport response.go | BND | EM-30 was incomplete: an offer with a limit worded with make, extend or "teklif" read as a rejection | fixed | zz_bughunt_r14a_test.go |
| SA-15 | salary.go | BND | Regression of SA-13: yearly or hourly pay "paid weekly" read as weekly pay | fixed | zz_bughunt_r14a_test.go |
| AU-11 | autopilot | STATE | Regression of AU-10: a job whose merge was undone was never scored or announced | fixed | zz_bughunt_r14a_test.go |
| AU-12 | autopilot | STATE | MT-8 was incomplete: the next tick 30 seconds later started the stopped scoring again | fixed | zz_bughunt_r14a_test.go |
| MT-9 | match Execute | STATE | Stop during the prefilter spent the daily scoring budget without a call | fixed | zz_bughunt_r14a_test.go |
| QU-10 | quality.go | BND | Regression of QU-9: a fee paid by İŞKUR or the state next to a denied fee was flagged | fixed | zz_bughunt_r14a_test.go |
| RM-3 | remind TodayCount | BND | Regression of RM-2: follow-ups due in the quiet hours or later the same day were not counted | fixed | zz_bughunt_r14a_test.go |
| WF-16 | webfetch Deadline | BND | WF-14 was incomplete: midnight with other offsets than +00 and +03 was the day before | fixed | zz_bughunt_r14a_test.go |
| PG-7 | programs detect.go | BND | Sibling of WF-14: a programme closed on its last day when the page writes midnight | fixed | zz_bughunt_r14a_test.go |
| YH-2 | youthall BuildRawJob | ERR | A maintenance page with status 200 was stored as a job and the real posting never read again | fixed | zz_bughunt_r14b_test.go |
| PG-8 | programs PersonFrom | BND | Without start dates the wrong school decided GPA and field | fixed | zz_bughunt_r14b_test.go |
| PG-9 | programs StateAt | BND | A programme with only a deadline counted as open for the whole next year | fixed | zz_bughunt_r14b_test.go |
| PG-10 | programs PersonFrom | BND | Sibling of PF-1: a graduate of this year was neither student nor graduate until January | fixed | zz_bughunt_r14b_test.go |
| PG-11 | programs Check | CONTRACT | "No class year in the profile" was the answer although it is there | fixed | zz_bughunt_r14b_test.go |
| PG-12 | programs link.go | BND | "yaz" matched "yazılım": a developer job carried the badge of a summer internship | fixed | zz_bughunt_r14b_test.go |
| PG-13 | programs youthall.go | BND | A shared link with a query string added the programme twice | fixed | zz_bughunt_r14b_test.go |
| AP-18 | apply keywords.go | BND | Go, Spring, Express and R counted as shown on the CV because of everyday words | fixed | zz_bughunt_r14b_test.go |
| IN-3 | insights market.go | BND | "Closing soon" used the UTC day: passed deadlines were listed after midnight | fixed | zz_bughunt_r14b_test.go |
| MT-10 | match rerank | STATE | Matching again after a profile change with a refused key or no provider deleted the old scores | fixed | zz_bughunt_r14d_test.go; found in the real app |
| EM-34 | emailimport response.go | BND | Regression of EM-31: an offer or invitation in a sentence with "was", "were" or "thank" was not seen | fixed | zz_bughunt_r15a_test.go |
| EM-35 | emailimport response.go | BND | "We offered the position to another candidate" and an offer "in the future" read as an offer | fixed | zz_bughunt_r15a_test.go |
| EM-36 | emailimport response.go | BND | "We cannot invite every applicant" in an acknowledgement read as a rejection | fixed | zz_bughunt_r15a_test.go |
| AU-13 | autopilot afterRerank | STATE | Regression of MT-10: the kept score of an older profile counted as judged and was announced | fixed | zz_bughunt_r15a_test.go |
| AP-19 | apply validate.go | BND | Regression of AP-18: "R&D" and "R & D" were flagged as the skill R | fixed | zz_bughunt_r15a_test.go |
| AP-20 | apply keywords.go | BND | Regression of AP-18: Go, Spring or R named in lower case or only in a tech list counted as missing | fixed | zz_bughunt_r15a_test.go |
| PG-14 | programs remind.go | STATE | Regression of PG-9: no closing reminder for a programme with only a deadline | fixed | zz_bughunt_r15a_test.go |
| QU-11 | quality.go | BND | "Eğitim ücreti İŞKUR tarafından karşılanır" was flagged as a fee | fixed | zz_bughunt_r15a_test.go |
| YH-3 | youthall Run | ERR | A run in which no page carried job data was reported as clean | fixed | zz_bughunt_r15a_test.go |
| YH-4 | youthall Run | STATE | Pages that fail every time took all slots of the page limit; new postings were never read | fixed | zz_bughunt_r15a_test.go |
| LM-7 | llm anthropic.go | ERR | A schema the Messages API refuses failed the request for good (interview feedback uses minimum/maximum) | fixed | zz_bughunt_r15c_test.go; simulated 400, not run against the real API |
| LM-8 | llm openai.go | ERR | A refusal or an answer cut at the token limit was retried as is and shown as "empty completion" | fixed | zz_bughunt_r15c_test.go |
| LM-9 | llm jsonx.go | BND | Reasoning that ends with a lone </think>: the draft was taken for the answer | fixed | zz_bughunt_r15c_test.go |
| LM-10 | llm cli.go | ERR | Vibe: an error on stdout with exit 1 was taken for the answer; OpenCode: the reason was lost | fixed | zz_bughunt_r15c_test.go |
| LM-11 | llm manager.go | STATE | An answer that arrived while the app was closing was thrown away and paid again | fixed | services/zz_bughunt_r15b_test.go |
| AP-21 | apply validate.go | BND | Percent in words and "%15-20" did not match the profile's figure | fixed | zz_bughunt_r15c_test.go |
| AP-22 | apply LetterFlags | CONTRACT | Letter: availability, years of experience and the user's own note were flagged as invented | fixed | zz_bughunt_r15c_test.go |
| AP-23 | apply validate.go | BND | "the rest of the team", "react to" were flagged as technologies | fixed | zz_bughunt_r15c_test.go |
| AP-24 | apply validate.go | BND | Greetings such as "Sayın Yetkili" were flagged as names | fixed | zz_bughunt_r15c_test.go |
| AP-25 | apply validate.go | BND | Compound number words ("yirmi beş", "twenty-five") read as separate numbers | fixed | zz_bughunt_r15c_test.go |
| AP-26 | apply Entail | ERR | Bullets the check did not answer were shown without any warning | fixed | zz_bughunt_r15c_test.go |
| AP-27 | apply validate.go | BND | "Managed" was inflation although the profile says "yönetti"; so were words of the posting's title | fixed | zz_bughunt_r15c_test.go |
| AP-28 | apply NormalizeSelection | BND | Fact ids copied with their brackets were dropped; a form question without an answer had no note | fixed | zz_bughunt_r15c_test.go |
| IV-4 | interview validator | BND | "10 bin" and "10,000" or "iki" and "2" differed: the whole preparation was rejected | fixed | zz_bughunt_r15c_test.go |
| PF-5 | profile importcv.go | BND | A master's at the bachelor's school was "already in the profile" | fixed | zz_bughunt_r15c_test.go |
| PF-6 | profile importcv.go | CONTRACT | CV import showed the model's own wording as the quote of a bullet | fixed | zz_bughunt_r15c_test.go |
| PL-6 | pipeline ExtractJob | CONC | A posting renamed during its extraction kept the summary and skills of the old one | fixed | services/zz_bughunt_r15b_test.go |
| MT-11 | match drain | CONC | A posting renamed during scoring showed the old posting's score as current | fixed | services/zz_bughunt_r15b_test.go |
| MT-12 | match Execute | CONC | Switching the profile at the start of a run marked its scores as current for the new profile | fixed | services/zz_bughunt_r15b_test.go |
| IN-4 | insights SetTaskDone | CONC | Two tasks of a learning plan ticked quickly: one tick was lost (the UI blocks this) | fixed | services/zz_bughunt_r15b_test.go |
| CO-16 | collect run | CONC | A company removed or switched off while a fetch waited or ran was fetched and stored; nothing closes its jobs | fixed | services/zz_bughunt_r15b_test.go |
| AP-29 | apply Generate | CONC | A job merged away while its package was written: the package stayed on the hidden copy | fixed | services/zz_bughunt_r15b_test.go |
| EM-37 | services email.go | CONC | The mail check overwrote a state the user had just set | fixed | services/zz_bughunt_r15b_test.go |
| BK-3 | backup | CONC | A double click on import or reset staged nothing or failed | fixed | services/zz_bughunt_r15b_test.go |
| ST-28 | store MatchCounts | STATE | "Profile changed: n results are old" counted merged, hidden and closed jobs, so it never went away | fixed | zz_bughunt_r16b_test.go |
| ST-30 | store MergeJobs | STATE | Interview preparation of the duplicate was hidden by the merge | fixed | zz_bughunt_r16b_test.go |
| ST-31 | store applications, insights, autopilot today | STATE | Lists showed the posting's deadline although the user had set another | fixed | zz_bughunt_r16b_test.go |
| ST-32 | store MergeJobs | CONTRACT | The refusal named the raw state in every UI language, and "new" for a job with notes | fixed | zz_bughunt_r16b_test.go |
| PL-7 | pipeline AddEmailJob; profile, programs, interview | CONTRACT | Turkish texts in the English UI: untitled postings, CV import, label kinds, unknown company, unknown question | fixed | zz_bughunt_r16b_test.go |
| SV-20 | services AddCompany | CONTRACT | The note "Elle eklendi" was stored in Turkish in every UI language | fixed | zz_bughunt_r16b_test.go |
| SV-21 | services AddCompany | BND | The same board name in another region, or "a.b" next to "a-b", could not be added | fixed | zz_bughunt_r16b_test.go |
| EM-38 | emailimport response.go | BND | Regression of EM-35: an offer with a reply deadline ("after Friday we will offer it to another candidate") read as a rejection | fixed | zz_bughunt_r16a_test.go |
| EM-39 | emailimport response.go | BND | Regression of EM-36: a rejection worded with "every candidate" was left out | fixed | zz_bughunt_r16a_test.go |
| EM-40 | emailimport response.go | BND | "Başka bir adaya teklif yaptık" read as an offer | fixed | zz_bughunt_r16a_test.go |
| EM-41 | emailimport response.go | BND | "Tüm adaylara dönüş yapamıyoruz" in an acknowledgement read as a rejection | fixed | zz_bughunt_r16a_test.go |
| EM-42 | emailimport response.go | BND | "We were delighted to meet you and would like to offer you" read as an earlier offer | fixed | zz_bughunt_r16a_test.go |
| AP-30 | apply validate.go | BND | Regression of AP-25: number words of two languages joined ("one hundred on-site", "on bin locations") | fixed | zz_bughunt_r16a_test.go |
| AP-31 | apply validate.go | BND | Regression of AP-21: a year before a dash became a percentage | fixed | zz_bughunt_r16a_test.go |
| AP-32 | apply validate.go | BND | "40 %", "forty percent", "yüzde kırk" and "15 to 20 percent" did not match "40%" | fixed | zz_bughunt_r16a_test.go, zz_bughunt_r16c_test.go |
| AP-33 | apply validate.go | BND | 13 to 19 were no number words and "one hundred and twenty" was two numbers | fixed | zz_bughunt_r16c_test.go |
| AP-34 | apply validate.go | BND | "200ms" in the profile did not support "200 ms" | fixed | zz_bughunt_r16c_test.go |
| AP-35 | apply validate.go | BND | "expertise" was flagged as inflation although the source has the word | fixed | zz_bughunt_r16c_test.go |
| IV-5 | interview validator | BND | Regression of IV-4: "50.000TL" and "25kg" neither supported a number nor counted as a claim | fixed | zz_bughunt_r16a_test.go |
| QU-12 | quality.go | BND | Regression of QU-11: a fee next to "devlet tarafından onaylı" or "karşılanmaz" gave no warning | fixed | zz_bughunt_r16a_test.go |
| YH-5 | youthall Run | ERR | The second run without any job data was reported as clean | fixed | zz_bughunt_r16a_test.go |
| PL-8 | pipeline EnqueueExtraction | CONC | A posting finished between queueing and marking stayed "queued" for good | fixed | seen once in 24 chaos runs; no direct reproduction |
| SA-16 | salary.go | BND | "$120,000/yr - $150,000/yr" lost its upper end | fixed | zz_bughunt_r16c_test.go |
| MT-13 | match filters.go | BND | Eligible students excluded: "3–4. sınıf", "en az 3. sınıf", "3. sınıftan itibaren" | fixed | zz_bughunt_r16c_test.go |
| MT-14 | match filters.go | BND | "en erken 2027" and "not before 2027" excluded later graduates | fixed | zz_bughunt_r16c_test.go |
| MT-15 | match filters.go | BND | Of "Almanca veya İngilizce" only the first language counted | fixed | zz_bughunt_r16c_test.go |
| TX-1 | textnorm Fold | BND | Decomposed letters, ligatures and É, Ó, Ä did not fold: CV import dropped entries as "not in the CV" | fixed | zz_bughunt_r16c_test.go |
| CO-17 | collect ResolvePlace | BND | "Dublin, OH, United States" was stored as Ireland, "Porto Alegre, Brazil" as Porto | fixed | zz_bughunt_r16c_test.go |
| SR-22 | sources decl_fetch.go | BND | "2027-01-15 10:00:00" and a "+0000" offset gave no date | fixed | zz_bughunt_r16c_test.go |
| DX-3 | doctext docxBody | BND | Word's non-breaking hyphen was dropped ("20192023") and text boxes were read twice | fixed | zz_bughunt_r16c_test.go |
| PF-7 | profile SetLabels, TranslateDialog | STATE | A translation proposal carried only a position: after a variant switch or a reorder it was written onto another entry | fixed | zz_bughunt_r17m_test.go |
| SV-22 | services profile ApplyImport, ApplyLabels, StrengthenApply | CONC | Loaded and saved in two locks, so a save in between was lost | fixed | zz_bughunt_r17m_test.go |
| EM-43 | emailimport response.go | BND | "If you do not reply, we will offer it to another candidate" marked the job rejected (from EM-38) | fixed | zz_bughunt_r17a_test.go |
| EM-44 | emailimport response.go | BND | "Tüm başvuruları değerlendirdik, maalesef başvurunuza…" was no rejection (from EM-41) | fixed | zz_bughunt_r17a_test.go |
| EM-45 | emailimport response.go | BND | An offer "also made to others" was read as a rejection (from EM-40) | fixed | zz_bughunt_r17a_test.go |
| CO-18 | collect countryAfter | BND | "Istanbul, Turkey or Berlin, Germany" became Istanbul, DE (from CO-17) | fixed | zz_bughunt_r17a_test.go |
| SA-17 | salary.go | BND | "$25/hour - 40 hours per week" became 25 to 40 (from SA-16) | fixed | zz_bughunt_r17a_test.go |
| AP-36 | apply Numbers | BND | 3PL, 2FA and 1on1 counted as claimed numbers and rejected the interview preparation (from IV-5) | fixed | zz_bughunt_r17a_test.go |
| AP-37 | apply sameWords | BND | An invented "head of" was not flagged any more (from AP-35) | fixed | zz_bughunt_r17a_test.go |
| AP-38 | apply groundNumbers | BND | "On bin" in a fact did not support 10.000 (from AP-30) | fixed | zz_bughunt_r17a_test.go |
| QU-13 | quality feeEmployer | BND | Training paid by the state was shown as suspicious (from QU-12) | fixed | zz_bughunt_r17a_test.go |
| MT-16 | match filters.go | BND | "lisansüstü" and "not after 2027" opened the graduation window (from MT-14) | fixed | zz_bughunt_r17a_test.go |
| ST-33 | store MergeJobs | STATE | Undoing a merge did not give back the interview preparation (from ST-30) | fixed | zz_bughunt_r17a_test.go |
| SV-23 | services AddCompany | BND | The same board in another letter case was added again (from SV-21) | fixed | zz_bughunt_r17a_test.go |
| ST-34 | store migrations | STATE | Jobs of employers with É, À, Ñ were closed and came back empty after the upgrade: migration 1235 renews the keys | fixed | zz_bughunt_r17b_test.go |
| ST-35 | store upsertJob | STATE | The same for C++ and C# jobs whose titles differ in case between sources | fixed | zz_bughunt_r17b_test.go |
| ST-36 | store migration 1234 | STATE | One of two notes of an employer stayed under a key nothing reads | fixed | zz_bughunt_r17b_test.go |
| BK-4 | backup PreBackup | ERR | A damaged database blocked the restore and the reset that would repair it | fixed | zz_bughunt_r17b_test.go |
| BK-5 | backup reset | CONTRACT | A reset deletes the named profile variants while the dialog says the profile stays | fixed (2026-12-24, owner: variants STAY) | reset drops only the db; profile.yaml, profile.active and profiles/*.yaml are kept; restore unchanged. zz_bughunt_bk5_test.go in internal/backup |
| BK-6 | backup Export | CONTRACT | The user's own sources/*.yaml are not in the backup | fixed (2026-12-24, owner: INCLUDE) | export zip carries sources/*.yaml(+yml), manifest gains a sources count (FormatVersion still 1); restore replaces live sources only when the archive has them. zz_bughunt_bk6_test.go in internal/backup |
| BK-7 | backup StageImport | ERR | A failed import threw away the good one staged before it | fixed | zz_bughunt_r17b_test.go |
| BK-8 | backup Export | BND | A linked profile.yaml or applications folder was left out without a word | fixed | zz_bughunt_r17b_test.go |
| CO-19 | collect fetchOne | ERR | A board without its id field closed all jobs but one and stayed green | fixed | zz_bughunt_r17c_test.go |
| SR-23 | smartrecruiters.go | ERR | A page shorter than asked for skipped postings, which were closed | fixed | zz_bughunt_r17c_test.go |
| SR-24 | sources decl_fetch.go | ERR | A 404 or null list after the last page threw away the pages read | fixed | zz_bughunt_r17c_test.go |
| SR-25 | sources decl_fetch.go | BND | An RSS item with link and atom:link got a joined, broken address | fixed | zz_bughunt_r17c_test.go |
| EM-46 | services SaveIMAP | STATE | Alerts of a newly added sender already in the mailbox were never read | fixed | zz_bughunt_r17c_test.go |
| EM-47 | emailimport imap.go | BND | A reply over 3 MB (offer with a PDF) was skipped for good: its first 512 KB are read now | fixed | zz_bughunt_r17c_test.go |
| EM-48 | emailimport imap.go | CONC | An alert arriving during a check could be passed over for good | fixed | zz_bughunt_r17c_test.go |
| PG-15 | programs notifyOpen | CONTRACT | A second opening in the same calendar year is not announced | fixed (2026-12-24, owner: announce EVERY opening) | live dedup key is now program:live:<id>:<YYYY-MM-DD> (opening day, local-normalized); same opening never twice, second opening in the same year notifies. zz_bughunt_pg15_test.go + r39C updated in internal/programs. Side effect accepted: a mid-window glitch flip notifies again |
| MN-3 | main.go, tray | STATE | Opening the window from the tray, a reminder or a second start took it out of the maximised or full-screen state | fixed | zz_bughunt_r18m_test.go |
| EM-49 | emailimport response.go | BND | "After careful consideration, we will offer the position to another candidate" became an offer (from EM-43) | fixed | zz_bughunt_r18a_test.go |
| EM-50 | emailimport response.go | BND | "Diğer adayları da değerlendirdikten sonra teklifi başka bir adaya yaptık" became an offer (from EM-45) | fixed | zz_bughunt_r18a_test.go |
| EM-51 | emailimport response.go | BND | "Tüm adaylara dönüş yapamıyoruz ... sizi arayacağız" became a rejection (from EM-44) | fixed | zz_bughunt_r18a_test.go |
| EM-52 | emailimport imap.go | STATE | Mails over 3 MB were handled after the newer small ones (from EM-47) | fixed | zz_bughunt_r18a_test.go |
| SA-18 | salary.go | BND | "$25/hour - $30" and "between $120,000 per year and $150,000 per year" lost the upper end (from SA-17) | fixed | zz_bughunt_r18a_test.go |
| CO-20 | collect countryAfter | BND | "Athens, Georgia, United States" became Greece, "New London, CT" London (from CO-18) | fixed | zz_bughunt_r18a_test.go |
| QU-14 | quality | BND | A fee was not flagged when the state pays something else in the sentence (from QU-13) | fixed | zz_bughunt_r18a_test.go |
| AP-39 | apply Numbers | BND | "500users" and "25kişi" passed unchecked (from AP-36) | fixed | zz_bughunt_r18a_test.go |
| ST-37 | store migration 1235 | STATE | A job with the user's notes, deadline or application was closed for its accented twin | fixed | zz_bughunt_r18a_test.go |
| ST-38 | store migration 1235 | STATE | Copies the user had merged were ignored, so the open job disappeared | fixed | zz_bughunt_r18a_test.go |
| ST-39 | store migration 1235 | STATE | An applied job lost its posting to a merely saved twin | fixed | zz_bughunt_r18a_test.go |
| MT-17 | match engine | STATE | Fields corrected by hand did not reach the hard filters of a job already ranked | fixed | zz_bughunt_r18c_test.go |
| MT-18 | match filters.go | BND | A city corrected by hand still passed through the board's location text | fixed | zz_bughunt_r18c_test.go |
| MT-19 | match engine | STATE | A run after a profile edit deleted the scores of jobs outside the top N; SPEC keeps them as old | fixed | zz_bughunt_r18c_test.go |
| MT-20 | match prefilter | ERR | A deleted embedding provider was replaced by keywords without a word | fixed | zz_bughunt_r18c_test.go |
| AP-40 | apply LinkedIn, LangVariant | CONTRACT | "Rewrite" always returned the cached text | fixed | zz_bughunt_r18c_test.go |
| PL-9 | pipeline, store | STATE | A failed second reading marked a job "failed" although its data was still there | fixed | zz_bughunt_r18c_test.go |
| SV-24 | services update | STATE | A failed check forgot the release found before, and the banner button did nothing | fixed | zz_bughunt_r18c_test.go |
| IN-5 | insights company card | BND | The website was missing when the board's slug differs from the employer's | fixed | zz_bughunt_r18c_test.go |
| ST-40 | store WeeklySummary | CONTRACT | "Applied" set by mistake and undone still counts this week | fixed (2026-12-24, owner: undone DROPS from the weekly count) | WeeklySummary joins jobs and counts only still-valid applications; job_state_history and the funnel ever-applied view unchanged. zz_bughunt_st40_test.go in internal/store |
| EM-53 | emailimport response.go | BND | Rejections that also say "only shortlisted" or "not every candidate" were dropped (worse than main) | fixed | zz_bughunt_r18b_test.go |
| EM-54 | emailimport response.go | BND | "Whether or not you have been selected" became a rejection (worse than main) | fixed | zz_bughunt_r18b_test.go |
| EM-55 | emailimport response.go | BND | Invitations that say how few were selected were dropped (worse than main) | fixed | zz_bughunt_r18b_test.go |
| EM-56 | emailimport response.go | BND | "Unfortunately we cannot cover travel expenses" beside an invitation became a rejection | fixed | zz_bughunt_r18b_test.go |
| EM-57 | emailimport response.go | BND | "If you have not heard from us within three weeks ..." became a rejection | fixed | zz_bughunt_r18b_test.go |
| EM-58 | emailimport response.go | BND | "Teklif yapamayacağımızı üzülerek bildiririz" and "seçilmediniz" became an offer or an interview | fixed | zz_bughunt_r18b_test.go |
| EM-59 | emailimport response.go | BND | Everyday rejections ("position has been filled", "farklı adaylarla ilerleme kararı") gave no outcome | fixed | zz_bughunt_r18b_test.go |
| EM-60 | emailimport response.go | BND | Notes on the process ("candidates who are not selected will be informed") changed the state | fixed | zz_bughunt_r18n_test.go |
| SA-19 | salary.go | BND | "45 saat/hafta 40.000 TL" became weekly pay (worse than main) | fixed | zz_bughunt_r18b_test.go |
| SA-20 | salary.go | BND | Yearly pay became monthly beside a small monthly perk (worse than main) | fixed | zz_bughunt_r18b_test.go |
| SA-21 | salary.go | BND | "Band 5 £28,407", "yıllık 14 gün izin" and "Yemek kartı 6.000 TL, maaş 50.000 TL" were misread | fixed | zz_bughunt_r18b_test.go |
| CO-21 | collect normalize.go | BND | "6 month contract - Data Analyst" became full time on a board that says so (worse than main) | fixed | zz_bughunt_r18b_test.go |
| AP-41 | apply validate.go | BND | "2024'ten" was read as the number ten; "1 yıl" was not supported by "one year" | fixed | zz_bughunt_r18b_test.go |
| QU-15 | quality | BND | Honest postings (cashier, salary to a bank account, Bitcoin company) were flagged | fixed | zz_bughunt_r18b_test.go |
| FS-1 | internal/profile, internal/backup | CONC | Windows: a file open for reading cannot be replaced, and one being replaced cannot be opened. A profile save or a backup that met another reader failed with a sharing violation (CI run on main) | fixed (medium) | internal/fsx waits up to 2 s for such errors; fsx_test.go, TestBughuntR15BChaos now also checks that every save succeeds |
| BK-19 | backup.go (Export) | CONC | A letter file or profile variant removed while a backup runs made the whole backup fail | fixed (medium) | internal/backup/zz_bughunt_r19_test.go |
| TS-1 | services/zz_bughunt_r15b_test.go | RES | "goroutines 2 -> 98" are the test servers and stores of 12 worlds, closed only at the end of the test; no app leak | rejected as an app bug; the test closes each world and asserts <= base+5 | 2 -> 3 |
| CI-1 | .github/workflows/ci.yml | CONTRACT | linux-core failed on main since internal/e2e tests import services (Wails) without cgo | fixed (medium) | built with -tags server |
| SEC-1 | llm cli.go runOpenCode | SEC | The adapter named no allowed tools | fixed (critical; details in the report to the owner) | internal/llm/zz_bughunt_r20_sec_test.go |
| SEC-2 | llm cli_more.go runGrok | SEC | The adapter's tool list was incomplete | fixed (medium) | internal/llm/zz_bughunt_r20_sec_test.go |
| SEC-3 | services/email.go | SEC | The stored mailbox password was sent to whatever server the settings name, also after a change of the server or an imported backup | fixed (medium) | password bound to its host; services/zz_bughunt_r20_sec_test.go |
| SEC-4 | backup.go StageImport | SEC | An imported backup chose the programs the app runs and the address a stored API key is sent to | fixed (medium) | keepMachine; services/zz_bughunt_r20_sec_test.go |
| SEC-5 | llm anthropic.go | SEC | X-Api-Key followed a redirect to another host | fixed (low) | internal/llm/zz_bughunt_r20_sec_test.go |
| SEC-6 | webfetch fetch.go publicHost | SEC | Loopback written in full-width characters passed the address check | fixed (low) | internal/webfetch/zz_bughunt_r20_test.go |
| SEC-7 | services/settings.go SaveProvider | SEC | A changed base URL with an empty key field keeps the old key (documented behaviour) | fixed after round 26 (owner decision): the key is asked for again when the server changes | TestStoredKeyStaysWithItsServer |
| SEC-8 | store jobs_csv.go | SEC | "; =" inside a title can start a cell where the list separator is ";"; escaping it breaks the CSV round trip | accepted (low) | - |
| FS-2 | internal/fsx | CONC | Windows: a file being replaced is missing for a moment, and a missing profile counts as an empty one (CI run of round 19) | fixed (medium) | calls of internal/fsx take turns; TestBughuntR19ReadersAndWriter |
| EM-70 | emailimport response.go | BND | A sentence with the decision and a later contact was dropped (side effect of round 18) | fixed (medium) | internal/emailimport/zz_bughunt_r19a_test.go, responses corpus |
| EM-71 | response.go | BND | "Unfortunately we cannot schedule an interview with you" became an interview (side effect of round 18) | fixed (high) | internal/emailimport/zz_bughunt_r19a_test.go, responses corpus |
| EM-72 | response.go | BND | An offer or invitation with an "unfortunately" detail became a rejection | fixed (medium) | internal/emailimport/zz_bughunt_r19a_test.go, responses corpus |
| EM-73 | response.go | BND | "After careful consideration, we have decided ..." was not seen as a decision | fixed (medium) | internal/emailimport/zz_bughunt_r19a_test.go, responses corpus |
| EM-74 | response.go | BND | A possible rejection counted as one ("if we are not moving forward ...") | fixed (medium) | internal/emailimport/zz_bughunt_r19a_test.go, responses corpus |
| EM-75 | response.go | BND | "Teklifimizi farklı bir adaya yaptık" became an offer; ordinary rejections were missed | fixed (medium) | internal/emailimport/zz_bughunt_r19a_test.go, responses corpus |
| EM-76 | response.go | BND | An acknowledgement with "unfortunately we cannot answer calls about applications" became a rejection | fixed (medium) | a soft word beside an acknowledgement decides nothing; responses corpus |
| SA-30 | salary.go isRange | BND | "$120,000 per year and $500 monthly" became the range 500-120,000 (side effect of round 18) | fixed (medium) | internal/salary TestBughuntR19BPayCorpus |
| SA-31 | salary.go nearestPeriod | BND | The period of another statement was applied to the pay ("70.000 TL + yıllık performans primi") | fixed (medium) | internal/salary TestBughuntR19BPayCorpus |
| SA-32 | salary.go | BND | Company money, or a perk named before the pay, was read as the pay | fixed (medium, 2 bugs) | internal/salary TestBughuntR19BPayCorpus |
| SA-33 | salary.go currencyAt | BND | The currency came from the first amount of the text | fixed (medium) | internal/salary TestBughuntR19BPayCorpus |
| SA-34 | salary.go | BND | "£500 a day", "Saat ücreti", "Weekly stipend" got the wrong period; "50.000 TL'ye varan" read as a figure | fixed (medium, 2 bugs) | internal/salary TestBughuntR19BPayCorpus |
| SA-35 | salary.go | BND | "33.000 maaş" was not read; "40.000 ve 50.000 TL arası" lost an end | fixed (low, 2 bugs) | internal/salary TestBughuntR19BPayCorpus |
| QU-20 | quality.go duty | BND | Real fees were hidden by duty words nearby (side effect of round 18) | fixed (medium) | internal/quality TestBughuntR19BFeeCorpus |
| QU-21 | quality.go | BND | Perks, trades and ordinary duties were flagged (gift card, wire transfer regulations, para yatırma işlemleri); Piramit Otel | fixed (medium 2, low 1) | internal/quality TestBughuntR19BFeeCorpus |
| CO-30 | collect normalize.go | BND | "Data Analyst (Contractor)" and "6-Month Contract ..." stayed full time | fixed (medium) | internal/collect/zz_bughunt_r19b_test.go |
| CO-31 | collect normalize.go | BND | "São Paulo" got no city | fixed (low) | internal/collect/zz_bughunt_r19b_test.go |
| MT-30 | match filters.go | CONTRACT | A city corrected to a district alone ("Kadıköy") does not match the preference İstanbul | rejected: the corrected value is taken as written | - |
| SEC-9 | llm manager.go | SEC | A provider could be given the name under which the mailbox password is stored (gap in SEC-3) | fixed (medium) | services/zz_bughunt_r21_test.go |
| SEC-10 | backup.go StageImport | SEC | An imported archive could contain database triggers or views, which undid the checks of SEC-4 | fixed (medium) | archives with them are refused; services/zz_bughunt_r21_test.go |
| FE-78 | EmailImportDialog.tsx | STATE | After a change of the server the dialog still showed the password as saved (side effect of SEC-3), and an old error stayed beside "Saved" | fixed (medium) | tsc and reading only |
| FE-79 | SettingsPage.tsx RouteRow | ERR | A model route that could not be saved showed no error | fixed (low) | tsc and reading only |
| FE-80 | emailimport imap.go, match filters.go, sources iskur.go, kariyerkapisi.go | CONTRACT | Five texts were Turkish in the English UI | fixed (low) | i18n tests |
| QU-22 | quality.go | PERF | The scan after a fetch or a merge took 28 s at 20,000 jobs | fixed (medium) | a rule runs only when one of its words is there; TestBughuntR19AssessIsFast, TestBughuntR19RuleWords |
| QU-23 | duplicates.go | PERF | The duplicate search allocated 1.25 GB at 20,000 jobs | fixed (medium) | TestBughuntR19DuplicatesMemory |
| ST-41 | store filter.go | PERF | A search for "C++" or "C#" took 10 s at 20,000 jobs and held the only connection | fixed (medium) | internal/store/zz_bughunt_r19_test.go |
| ST-42 | store filter.go, migration 1236 | PERF | The counts beside the job list read the whole table | fixed (medium) | internal/store/zz_bughunt_r19_test.go |
| SA-36 | salary.go Parse | PERF | The time to read a pay text grew with the square of its length | fixed (low) | only the first 2,000 bytes are read; TestBughuntR19LongText |
| AU-14 | autopilot.go extract | PERF | An idle tick read the full texts of all candidate jobs | fixed (low) | internal/autopilot/zz_bughunt_r19_test.go |
| SA-37 | salary.go | BND | A perk or budget was read as the pay (partly a side effect of round 20) | fixed (medium) | internal/salary/zz_bughunt_r21b_test.go, pay corpus |
| SA-38 | salary.go | BND | A text that names only a perk gave a pay | fixed (medium) | internal/salary/zz_bughunt_r21b_test.go, pay corpus |
| SA-39 | salary.go | BND | Amounts in currencies the app does not know became lira | fixed (medium) | internal/salary/zz_bughunt_r21b_test.go, pay corpus |
| SA-40 | salary.go | BND | C$, A$ and NT$ were read as US dollars | fixed (medium) | internal/salary/zz_bughunt_r21b_test.go, pay corpus |
| SA-41 | salary.go | BND | The end of a range written with US$ was lost; "brutto" was not read | fixed (low) | internal/salary/zz_bughunt_r21b_test.go, pay corpus |
| QU-24 | quality.go | BND | Honest gift cards, bonuses and payroll duties were flagged as a fee | fixed (medium) | internal/quality/zz_bughunt_r21b_test.go |
| QU-25 | quality.go | BND | Handling fees as the work was flagged as a fee asked of the candidate | fixed (medium) | internal/quality/zz_bughunt_r21b_test.go |
| CO-32 | collect normalize.go countryIn | BND | "Remote (US)" and "US Remote" got no country, so the filter for foreign remote jobs let them pass | fixed (medium) | internal/collect/zz_bughunt_r21b_test.go |
| EM-77 | response.go | BND | An acknowledgement that describes a possible later step ("shortlisted candidates will be invited") became an interview or an offer | fixed (medium) | TestBughuntR21APossibleInvitation, responses corpus |
| EM-78 | response.go reOfferToOtherTR | BND | "Başka bir arkadaşımıza teklif yaptık" became an offer | fixed (medium) | TestBughuntR21AOfferToSomebodyElse, responses corpus |
| EM-79 | response.go | BND | "Unfortunately" about a day or a delay became a rejection | fixed (medium) | TestBughuntR21AUnfortunateDay, responses corpus |
| EM-80 | response.go verdict | BND | Common plain rejections ("the position has been filled", "kabul edilememiştir") and informal Turkish gave no outcome | fixed (medium; common forms) | TestBughuntR21APlainOutcomes, responses corpus |
| EM-81 | response.go | BND | Plain invitations and offers without the usual words were missed | fixed (medium; common forms) | TestBughuntR21APlainOutcomes, responses corpus |
| IM-5 | go-imap v2.0.0-beta.10 (dependency) | CONC | go test -race reports the library's reader and literal reader sharing a buffer when a connection dies inside a message; the mail check still returns an error (older than this hunt) | accepted (low): in the library, CI runs without -race | TestBughuntR17CConnectionLostMidFetch with -race |
| EM-82 | emailimport response.go verdict | BND | An acknowledgement with "if the position is filled, we will close your application" became a rejection (side effect of round 21) | fixed (medium) | internal/emailimport/zz_bughunt_r22_test.go |
| EM-83 | response.go reTurnedDown, reStill | BND | "Moving ... with other companies", a hired referral and "Pozisyon kapandı mı?" became rejections (side effect of round 21) | fixed (medium) | internal/emailimport/zz_bughunt_r22_test.go |
| EM-84 | response.go | BND | "uygun bulmadık", "selected for the next round" and "please book a time for your interview" gave no outcome | fixed (medium) | internal/emailimport/zz_bughunt_r22_test.go |
| EM-85 | response.go | BND | Still missed on 104 new mails: "You got the job", "put this role on hold", "kontenjanımız dolmuştur", free-form answers ("a closer match"), "phone screen" | open (low): missed, never wrong; no more special cases on purpose | - |
| SA-42 | salary.go reOther | BND | "2000 kcal" was read as the Czech currency, so the pay beside it was dropped | fixed (low) | internal/salary/zz_bughunt_r22_test.go |
| SEC-11 | backup.go keepMachine | SEC | The import checks compared names with their case, SQL and the Windows key store do not | fixed (medium) | services/zz_bughunt_r22_test.go |
| R22-a | quality.go, normalize.go countryIn, filter.go, duplicates.go, autopilot.go extract | BND | Round 21's word check, country rule, search by index, lazy shingles and candidate query: 27 fee texts, 37 pay texts and 30 places tried | rejected: no wrong result beyond SA-42 | - |
| SEC-12 | services/jobs.go GetJob, JobDetail.tsx | SEC | The description shown as HTML was cleaned only when a job was fetched, not when it came from an imported backup (corrects R3-a) | fixed (high; details in the report to the owner) | services/zz_bughunt_r23_test.go; real app in server mode |
| FE-81 | StrengthenDialog.tsx ask | STATE | "Back" and "to questions" again emptied every answer already typed | fixed (medium) | real app in server mode: the answer is kept |
| FE-82 | PackageScreen.tsx, ExportTab.tsx | STATE | Leaving the export tab forgot a running LinkedIn or CV call and its result; a second paid call could be started (also closes FE-42) | fixed (low) | real app in server mode: the texts are kept, and go when the CV changes |
| FE-83 | AddDialog.tsx, AddCompanyDialog.tsx, SettingsPage.tsx RouteRow | ERR | An old error stayed after closing the dialog or choosing another value | fixed (low) | tsc and reading |
| R23-a | EmailImportDialog.tsx ImapTab, SettingsPage.tsx RouteRow | STATE | The two frontend fixes of round 21 (FE-78, FE-79), read again with the methods they call | rejected: correct; GetIMAP never fails | the error of a missing server seen in the real app |
| EM-86 | emailimport response.go ownText | BND | The history Outlook puts under a reply (only a From/Sent/To head) was read as the new message, so an old invitation could move the job | fixed (high) | internal/emailimport/zz_bughunt_r24_test.go; forwarded mails and meeting times stay |
| EM-87 | response.go rawBody | BND | "Please view this e-mail in an HTML client" hid the decision in the HTML part | fixed (medium) | internal/emailimport/zz_bughunt_r24_test.go |
| EM-88 | mime.go walkEntity | BND | An unquoted boundary with "=" turned the raw source into the text | fixed (medium) | internal/emailimport/zz_bughunt_r24_test.go |
| EM-89 | mime.go decodeBody | ERR | One stray byte cut the rest of a quoted-printable part without a word | fixed (low) | internal/emailimport/zz_bughunt_r24_test.go |
| EM-90 | urls.go reGlassdoor | SEC | Look-alike domains counted as Glassdoor | fixed (low) | internal/emailimport/zz_bughunt_r24_test.go |
| DX-3 | doctext.go Docx | BND | Page footers, where many CVs keep the contact line, were ignored | fixed (medium) | internal/doctext/zz_bughunt_r24_test.go |
| DX-4 | doctext.go Docx | BND | A document whose main part is numbered (document2.xml) was refused | fixed (low) | internal/doctext/zz_bughunt_r24_test.go |
| DX-5 | doctext.go docxBody | BND | Text moved with tracked changes appeared twice | fixed (low) | internal/doctext/zz_bughunt_r24_test.go |
| DX-6 | doctext.go Docx | RES | The size limit held per page header, not for all of them | fixed (low) | internal/doctext/zz_bughunt_r24_test.go |
| PT-7 | pdftext.go viaGoContext | RES | A few KB of PDF could unpack to a page that takes gigabytes of memory | fixed (low) | 4 MB per page, 32 MB per file; internal/pdftext/zz_bughunt_r24_test.go |
| PR-1 | profile importcv.go ProposeFromCV | ERR | A CV is cut at 30,000 characters without telling the user | fixed after round 26 (owner decision): the review says how much was read | TestLongCVSaysHowMuchWasRead |
| SEC-13 | llm cli_more.go codex | SEC | Codex was started with more of its tools than the task needs (same class as the 0.9.1 fix) | fixed (high; details in the report to the owner) | internal/llm/zz_bughunt_r25_test.go; checked with the real program, 0.140, 0.154 and 0.179, against a local stand-in for the model |
| SEC-14 | llm cli_more.go copilot, cli.go StripEnv | SEC | The same for GitHub Copilot CLI, and approval settings of the user's shell reached it | fixed (medium) | the same test file; real program, 1.0.45 and current |
| SEC-15 | llm cli_more.go gemini, qwen | SEC | The same for Gemini CLI and Qwen Code; their plan mode already limited the damage | fixed (low) | the same test file; real programs, old and current versions |
| LM-12 | llm cli_more.go gemini | CONTRACT | Gemini CLI refused every request: unattended it does not run in a folder it does not trust, and each request has its own new folder | fixed (medium) | the same test file; real program, 0.41 and current |
| SEC-16 | llm cli_more.go agy | SEC | The program cannot be installed on the test machine and its reference page was not reachable, so what it offers the model is not checked. Later checked with 1.5.32: file and command tools were usable | fixed after round 26: denied per run; web search stays | TestCLIAgy, live check |
| R25-a | llm cli.go, cli_more.go claude, opencode, vibe, grok | SEC | The same class was looked for in the other four | rejected | all four are started with a list of what is left; opencode was also run (nothing offered); the other three were only read |
| PR-5 | profile importcv.go | CONTRACT | CV import checked only the quote of an entry: an employer, certificate, note, issuer or date that is not in the CV could be offered, the note without being shown; words passed as a phone number | fixed (medium) | internal/profile/zz_bughunt_r26_test.go, with a test that real entries stay |
| AP-42 | apply answers.go isInternshipJob | BND | "International ..." and "Internal ..." jobs were taken for internships in the form answers and the letter | fixed (medium) | internal/apply/zz_bughunt_r26_test.go |
| AP-43 | apply extras.go LangVariant | STATE | The CV in the other language was written from the profile, not from the bullets the user had edited | fixed (medium) | internal/apply/zz_bughunt_r26_test.go |
| AP-44 | apply engine.go Generate | STATE | A new package over an old one emptied the letter and the answers when their calls failed | fixed (low) | internal/apply/zz_bughunt_r26_test.go |
| AP-45 | apply generate.go availabilityLine | BND | "internship length: 3-0 months" in the letter prompt when only one bound is set | fixed (low) | internal/apply/zz_bughunt_r26_test.go |
| IV-6 | interview.go Feedback | CONTRACT | The computed years of experience were reported as not in the profile (class of AP-22) | fixed (low) | internal/interview/zz_bughunt_r26_test.go |
| LM-13 | llm manager.go RunOn | CONC | The same question asked twice at once was paid twice | fixed (low) | internal/interview/zz_bughunt_r26b_test.go, -race |
| MT-31 | match filters.go checkLanguages | CONTRACT | One Turkish text in the English UI | fixed (low) | internal/match/zz_bughunt_r26_test.go |
| SR-26 | sources hackernews.go | BND | A link beside the company name became part of the name, so the job was listed twice or dropped | fixed (medium; a name that is only a link stays, found in the review of this diff) | internal/sources/zz_bughunt_r26_test.go |
| SR-27 | sources kariyerkapisi.go, secretcv.go, greenhouse.go, recruitee.go, decl_fetch.go | BND | A deadline at midnight closed the job a day early (class of WF-14, WF-16); a date written 20270131 was read as 1970 | fixed (medium) | internal/sources/zz_bughunt_r26_test.go |
| SR-28 | sources greenhouse.go employmentFromLabel, secretcv.go | BND | "Full-time (International)" was read as an internship | fixed (medium) | internal/sources/zz_bughunt_r26_test.go |
| SR-29 | sources hackernews.go, textnorm | BND | "Hybrid (2 days remote)" and "remote not possible" were read as remote | fixed (low) | internal/sources/zz_bughunt_r26_test.go; "Remote (EU) or hybrid" stays remote |
| SR-30 | sources lever.go | BND | Hourly pay was rounded to whole units | fixed (low) | internal/sources/zz_bughunt_r26_test.go |
| WF-17 | webfetch jsonld.go | BND | HTML entities in JSON-LD values stayed in titles, companies and descriptions | fixed (medium) | internal/youthall/zz_bughunt_r26_test.go |
| WF-18 | webfetch jsonld.go | BND | A line break inside a JSON-LD string made the whole posting unreadable | fixed (medium) | internal/youthall/zz_bughunt_r26_test.go |
| YH-6 | youthall.go fetchOne | STATE | One short 404 hid a listed page for good; a page is now given up after the second one | fixed (medium) | internal/youthall/zz_bughunt_r26_test.go |
| CO-33 | collect.go | ERR | The check for postings that all have the same id left out feeds, which then closed their own jobs | fixed (medium) | internal/sources/zz_bughunt_r26_test.go |
| EM-91 | emailimport mime.go decodeHeader | BND | A header that names UTF-8 and holds other bytes gave invalid text (found by fuzzing) | fixed (low) | internal/emailimport/zz_bughunt_r26_test.go |
| FE-84 | ExportTab.tsx | STATE | From FE-82: a result that arrived after the CV had changed was still shown | fixed (low) | real app in server mode with a delayed answer |
| WF-19 | webfetch jsonld.go, decl_fetch.go, collect HTMLToText | BND | Only the first place of a JSON-LD posting is kept and an address in plain text is not read; Atom content of type xhtml is empty; words are joined across hr, main, summary and center | fixed (low) | zz_bughunt_r27a_test.go in webfetch and collect, zz_bughunt_r27a2_test.go in sources |
| R26-a | autopilot.go syncExtraction | CONC | The daily limit is exceeded through refunds of jobs the autopilot did not queue | rejected | not reachable in the normal flow; only a very short race is left |
| PR-6 | profile importcv.go named | BND | Import dropped every employer whose name has no word of three letters (H&M, D&R, AT&T), and such roles (from PR-5 of round 26) | fixed (medium) | internal/profile/zz_bughunt_r27a_test.go |
| AP-46 | apply engine.go Generate | STATE | From AP-44: a package made again in the other language kept the old letter and answers when their calls failed | fixed (low) | internal/apply/zz_bughunt_r27a_test.go |
| WF-20 | webfetch jsonld.go | BND | Missed siblings of WF-17: places, course and organiser names kept their HTML entities ("&#304;stanbul"), so the city was unknown | fixed (medium) | internal/webfetch/zz_bughunt_r27a_test.go |
| SR-31 | sources lever.go | BND | A pay range with one end ("50000–0") was not read at all | fixed (low) | internal/sources/zz_bughunt_r27a_test.go |
| CO-34 | collect scheduler.go | STATE | The refresh interval was measured on the monotonic clock, which stops while the computer sleeps: a refresh due overnight came hours late | fixed (medium) | internal/collect/zz_bughunt_r27b_test.go; sleep simulated, not run on a Mac |
| CO-35 | collect scheduler.go, collect.go, services data.go, update.go, onboarding.go | STATE | A "last run" saved while the clock was wrong (in the future) stopped refresh, Remotive, backup and update checks until that date | fixed (low) | zz_bughunt_r27b_test.go in collect and services; update.go and onboarding.go without a test of their own |
| SR-32 | sources profile_queries.go | BND | With two cities the fourth and later target roles were never searched | fixed (medium) | internal/sources/zz_bughunt_r27b_test.go |
| SR-33 | sources decl_load.go, services sources_custom.go | STATE | Errors of broken source files were always shown in Turkish | fixed (low) | internal/sources/zz_bughunt_r27b_test.go |
| WF-21 | webfetch robots.go | CONTRACT | Only the first of several groups for the same agent counted, so a Disallow in the second was ignored | fixed (low) | internal/webfetch/zz_bughunt_r27b_test.go |
| CO-36 | collect normalize.go, store migration 1237 | STATE | All calls of one public body with the same general title were one job on Kariyer Kapısı: a new call inherited "hidden" or "applied" (class of CO-7) | fixed (medium) | internal/collect and internal/store zz_bughunt_r27C_test.go |
| SR-34 | sources kariyerkapisi.go | BND | Table cells and list items ran together; a midnight deadline showed "00:00" in the summary | fixed (low) | internal/sources/zz_bughunt_r27C_test.go; hand-written BBCode |
| SR-35 | sources greenhouse.go, secretcv.go, collect normalize.go | BND | "Kısmi süreli", "Tam süreli", and on label-only sources every Turkish job type, were unknown | fixed (low) | internal/sources/zz_bughunt_r27C_test.go |
| EM-92 | response.go | BND | "Unfortunately" about something practical (a room, a postcode, an attachment, an out-of-office reply) marked the job rejected. The sentence itself must now say no (reSoftNo) | fixed (high) | internal/emailimport/testdata/responses_r27.txt (202 lines), zz_bughunt_r27d_test.go |
| EM-93 | response.go | BND | An offer with "otherwise the position will be offered to another candidate" marked the job rejected | fixed (high) | internal/emailimport/testdata/responses_r27.txt (202 lines), zz_bughunt_r27d_test.go |
| EM-94 | response.go | BND | Somebody else's offer became an offer to the reader | fixed (medium) | internal/emailimport/testdata/responses_r27.txt (202 lines), zz_bughunt_r27d_test.go |
| EM-95 | response.go | BND | "Has not been rejected", "your photo was rejected", "if you are not selected we will let you know" and similar were rejections | fixed (medium) | internal/emailimport/testdata/responses_r27.txt (202 lines), zz_bughunt_r27d_test.go |
| EM-96 | response.go | BND | Letters of a bank, shop or operator to its customer, and career newsletters, moved the job | fixed (medium) | internal/emailimport/testdata/responses_r27.txt (202 lines), zz_bughunt_r27d_test.go |
| EM-97 | response.go | BND | "Not yet able to confirm your second interview" became an interview | fixed (low) | internal/emailimport/testdata/responses_r27.txt (202 lines), zz_bughunt_r27d_test.go |
| EM-98 | response.go companyHints, services email.go | STATE | A mail of company A moved the job of company B that its text only mentioned | fixed (medium) | services/zz_bughunt_r27d_test.go |
| SA-43 | salary.go | BND | Hourly and daily pay in other words ("saat başı", "günde", "pd") was read as monthly | fixed (medium) | internal/salary/testdata/pay.txt; migration 1238 reads stored texts again |
| SA-44 | salary.go | BND | Pay per piece (parcel, visit, mile) became monthly or hourly pay | fixed (medium) | internal/salary/testdata/pay.txt |
| SA-45 | salary.go | BND | "47 bin 500 TL" was read as 500 TL | fixed (medium) | internal/salary/testdata/pay.txt |
| SA-46 | salary.go | BND | Fortnightly pay became monthly; "2 asgari ücret" and "%20 fazlası" one minimum wage | fixed (low) | internal/salary/testdata/pay.txt |
| QU-26 | quality.go | BND | Honest postings (the employer pays the fee, a starter kit is given, cashier duties) were flagged as suspicious | fixed (medium) | internal/quality/zz_bughunt_r27d_test.go |
| R27-a | iskur.go, collect limiter, youthall, tracker, remind, update, typst, insights plan and salary, services onboarding, data, programs | STATE, CONC | Read completely; a user YAML that panics, limiter races, partial results that close jobs, a 429 that blocks other sources were looked for | rejected: nothing found | - |
| EM-99 | response.go reSoftNo | BND | From EM-92: "unfortunately" counted only with a narrow list of wordings, so many plain rejections gave nothing ("no longer vacant", "başvurunuz elendi"). More kinds of wording; a mail that takes leave and asks nothing is a no (reFarewell) | fixed (high) | internal/emailimport/testdata/responses_r28.txt (about 430 mails), zz_bughunt_r28A_test.go |
| EM-100 | response.go reAsks | BND | From round 27: any question ("May we keep your CV?") cancelled a clear rejection. The rule is gone | fixed (high) | internal/emailimport/testdata/responses_r28.txt (about 430 mails), zz_bughunt_r28A_test.go |
| EM-101 | response.go companyHints, services email.go | STATE | From EM-98: a mail of an agency or parent company about a job elsewhere no longer found that job. Mentioned names count when nothing else matches, as whole names only | fixed (medium) | services/zz_bughunt_r28A_test.go |
| EM-102 | response.go reOtherOffer | BND | From EM-94: "Şirketimiz size ... teklif etmektedir" was somebody else's offer | fixed (medium) | internal/emailimport/testdata/responses_r28.txt (about 430 mails), zz_bughunt_r28A_test.go |
| EM-103 | response.go reThing | BND | From EM-95: "Başvuru dosyanız reddedilmiştir" gave nothing | fixed (medium) | internal/emailimport/testdata/responses_r28.txt (about 430 mails), zz_bughunt_r28A_test.go |
| EM-104 | response.go | BND | From EM-96: mails about loan officer and newsletter editor jobs were dropped as customer letters | fixed (low) | internal/emailimport/testdata/responses_r28.txt (about 430 mails), zz_bughunt_r28A_test.go |
| EM-105 | extract.go isNoise | BND | Turkish buttons with a capital İ or I ("İlanı İncele", "HIZLI BAŞVUR") became the job title of an alert mail; (?i) does not fold them | fixed (medium) | internal/emailimport/zz_bughunt_r28C_test.go |
| EM-106 | mime.go walkEntity | BND | One broken Content-Type parameter made the part text/plain: markup or PDF bytes became the mail text | fixed (low) | internal/emailimport/zz_bughunt_r28C_test.go |
| EM-107 | services email.go CheckIMAP | CONC | Senders saved during an import check: the old check stored its position over the reset one | fixed (low) | services/zz_bughunt_r28C_test.go; not reproduced in the UI |
| SA-47 | salary.go | BND | From SA-43: "38.000 TL, saat başı mesai ücreti 250 TL" became 38,000 per hour | fixed (medium) | internal/salary/zz_bughunt_r28A_test.go |
| SA-48 | salary.go numberTokens | BND | From SA-44: "$45 per visit, 5-7 visits a day" became 5 to 7 USD a day | fixed (low) | internal/salary/zz_bughunt_r28A_test.go |
| QU-27 | quality.go | BND | From QU-26: fees asked of the reader ("Eğitim ücreti tarafınıza aittir", "Pay $99 for your starter kit") were no longer flagged | fixed (medium) | internal/quality/zz_bughunt_r28A_test.go |
| CO-37 | store migration 1237 | STATE | From CO-36: a call that shared a job before the upgrade came back without its text for one run | fixed (medium) | internal/collect/zz_bughunt_r28C_test.go |
| MT-32 | match filters.go checkLanguages | BND | "İngilizce, Almanca veya Rusça" excluded speakers of one of them; "Almanca, İngilizce" checked only one | fixed (medium) | internal/match/zz_bughunt_r28B_test.go |
| MT-33 | match filters.go checkLanguages | BND | A language named only as an advantage excluded the job | fixed (medium) | internal/match/zz_bughunt_r28B_test.go |
| MT-34 | match filters.go checkLanguages | BND | "B2/C1 İngilizce" demanded C1; "English/İngilizce" in the profile was not recognised | fixed (low) | internal/match/zz_bughunt_r28B_test.go |
| MT-35 | match filters.go checkLanguages | CONTRACT | Only Turkish was exempt as an unlisted own language: a user in the UK lost every "English (fluent)" job | fixed (medium) | internal/match/zz_bughunt_r28B_test.go |
| MT-36 | match filters.go checkClassYear | BND | Eligible students were excluded: "son 2 sınıf", "2. sınıfı tamamlamış", "lisans veya yüksek lisans", school grades | fixed (medium) | internal/match/zz_bughunt_r28B_test.go |
| MT-37 | match filters.go checkGraduation, profile facts.go | BND | A finished bachelor's degree did not count for somebody in a master's programme; "2026 itibarıyla" excluded earlier graduates | fixed (low) | internal/match/zz_bughunt_r28B_test.go |
| MT-38 | match filters.go checkLocation | BND | "Türkiye Geneli" was another city | fixed (low) | internal/match/zz_bughunt_r28B_test.go |
| MT-39 | match filters.go checkLocation | BND | "Köln" did not match "Cologne" (about 30 cities) | fixed (low) | internal/match/zz_bughunt_r28B_test.go |
| MT-40 | model RemoteOpenTerms | BND | Remote postings that name the user's country among others (AT, US, GB, CA) were excluded | fixed (medium) | internal/match/zz_bughunt_r28B_test.go |
| MT-41 | match engine.go, store match.go | STATE | From MT-17: a "score anyway" result was replaced by "filtered out" in the next run | fixed (low) | internal/store/zz_bughunt_r28B_test.go |
| MT-42 | match engine.go, store match.go | STATE | A job read by the AI after its score kept the score although the reading excludes it | fixed (low) | internal/store/zz_bughunt_r28B_test.go |
| ST-43 | store filter.go remoteOpenSQL | BND | Two-letter place terms matched inside words ("at" in "United States") | fixed (low) | internal/store/zz_bughunt_r28B_test.go |
| PL-10 | pipeline extract.go, services jobs.go | CONTRACT | Country "UK" was stored beside "GB" | fixed (low) | zz_bughunt_r28B_test.go in pipeline and services |
| PL-11 | pipeline manual.go AddByURL | STATE | Two pages of one site with the same title became one job, and the second overwrote the first (class of CO-7) | fixed (medium) | internal/pipeline/zz_bughunt_r28B_test.go |
| AP-47 | apply engine.go Regenerate | STATE | A cleared motivation note was used again on a rewrite | fixed (medium) | internal/apply/zz_bughunt_r28f_test.go |
| AP-48 | apply engine.go, CvTab.tsx | STATE | Removed or reordered bullets were lost by a regeneration without the question | fixed (medium) | internal/apply/zz_bughunt_r28f_test.go |
| IN-6 | insights plan.go | CONC | Two requests for one learning plan made two paid calls | fixed (medium) | internal/insights/zz_bughunt_r28f_test.go |
| AU-15 | autopilot today.go, TodayPage.tsx | BND | The number of new matches stopped at 12 | fixed (medium) | internal/autopilot/zz_bughunt_r28f_test.go |
| FE-85 | ExportTab.tsx | STATE | A letter edit cleared the plain-text CV and a running paid CV in the other language | fixed (medium) | real app in server mode, before and after |
| FE-86 | PackageScreen.tsx, InterviewDialog.tsx | STATE | A generation that failed after its screen was left was never told | fixed (medium) | real app in server mode, before and after |
| FE-87 | LetterTab.tsx, CvTab.tsx, AnswersTab.tsx | CONC | A text changed back during a save stayed stored in its middle form | fixed (low) | real app in server mode, before and after (letter tab) |
| FE-88 | CvTab.tsx, AtsTab.tsx | STATE | The preview was not made again after a visit to the profile | fixed (low) | real app in server mode, before and after |
| FE-89 | lib/salary.ts | BND | Hourly pay was shown without cents | fixed (low) | real app in server mode, before and after |
| FE-90 | lib/format.ts | BND | A bare date was shown one day early west of UTC | fixed (low) | real app in server mode, before and after |
| FE-91 | MarketTab.tsx, charts.tsx | BND | Market numbers without digit grouping | fixed (low) | real app in server mode, before and after |
| FE-92 | EmailResponsesPanel.tsx | STATE | A load error stayed after a good load | fixed (low) | real app in server mode, before and after |
| FE-93 | ViewDialogs.tsx | STATE | The error of one deletion was shown in the dialog of the next | fixed (low) | read, not run |
| FE-94 | TableView.tsx | CONTRACT | A passed deadline was red for jobs already applied to; the board shows it only before the application | fixed (low) | read, not run |
| FE-95 | SourcesPage.tsx | ERR | The refresh interval kept the new value when saving failed | fixed (low) | read, not run |
| FE-96 | ApplicationsPage.tsx | ERR | A load error was shown with an endless spinner | fixed (low) | read, not run |
| FE-97 | CustomSources.tsx | ERR | The load error of the section was never shown | fixed (low) | read, not run |
| EM-108 | response.go reFarewell | BND | From EM-99: "unfortunately" about the application plus "Thank you for your interest" or "Good luck!" was a rejection (delays, a new room, a damaged file, exam notices). Only a real farewell counts, and only when nothing is still to come | fixed (high) | internal/emailimport/testdata/responses_r29.txt (204 mails), zz_bughunt_r29A_test.go |
| EM-109 | response.go reSoftNo, reDetail | BND | From EM-99: "still with a candidate", "yükleme başarısız oldu", "testin süresi doldu", an offer that "could not match the salary" were rejections | fixed (medium) | internal/emailimport/testdata/responses_r29.txt (204 mails), zz_bughunt_r29A_test.go |
| MT-43 | match filters.go checkLanguages | BND | From MT-32: "ikinci bir yabancı dil (Almanca, Rusça, Arapça)" demanded every language | fixed (medium) | internal/match/zz_bughunt_r29A_test.go |
| MT-44 | match filters.go langNice | BND | From MT-33: "artıdır", "nice-to-have", "ideally" still excluded; "German plus English" was only an advantage | fixed (medium) | internal/match/zz_bughunt_r29A_test.go |
| MT-45 | match filters.go checkLanguages | BND | "English (native/fluent)" demanded a native speaker | fixed (low) | internal/match/zz_bughunt_r29A_test.go |
| MT-46 | match filters.go checkClassYear | BND | "Penultimate or final year" and "Lisans (tercihen yüksek lisans)" excluded eligible students | fixed (medium) | internal/match/zz_bughunt_r29A_test.go |
| MT-47 | match filters.go, model.go | BND | City "Turkey" was another city; "Remote - DACH" was closed to Austria and Switzerland | fixed (low) | internal/match/zz_bughunt_r29A_test.go |
| SA-49 | salary.go | BND | From SA-47: "Net 40.000 TL (saat başı mesai: 220 TL)" was still pay per hour | fixed (medium) | internal/salary/zz_bughunt_r29A_test.go |
| QU-28 | quality.go | BND | From QU-27: "You pay nothing: we cover the training fee" and "We pay the training fee" were flagged | fixed (low) | internal/quality/zz_bughunt_r29A_test.go |
| LM-14 | llm types.go FaultOf | ERR | An unknown or retired model that comes as HTTP 400 was blamed on the posting: the autopilot dropped each one and used up the limits (class of LM-5) | fixed (medium) | zz_bughunt_r29B_test.go in llm and autopilot; provider texts written from memory |
| AU-16 | autopilot.go extract | STATE | Postings too old to be scored were still read by a paid call | fixed (medium) | internal/autopilot/zz_bughunt_r29B_test.go |
| PT-9 | pdftext.go viaGo | BND | CVs made with LibreOffice and read without pdftotext (usual on macOS and Windows) lost one letter per font, so every "t" could be gone. The extra glyph is found by its position now | fixed (high) | internal/pdftext/zz_bughunt_r29C_test.go |
| PT-10 | pdftext.go viaGo | BND | Table cells and right-aligned text ran together ("İngilizceB2") | fixed (medium) | internal/pdftext/zz_bughunt_r29C_test.go |
| PT-11 | pdftext.go viaGo | BND | Simple fonts with an Encoding dictionary (Type 3 fonts of Chrome) are read as garbage without pdftotext; needs a decoder of our own | fixed in round 30 (high) | the whole text of CVs that Chrome saves with web fonts; internal/pdftext/zz_bughunt_r30B_test.go |
| DX-7 | doctext.go docxBody | BND | Word's header tab and text boxes glued words, so the import lost the name | fixed (medium) | internal/doctext/zz_bughunt_r29C_test.go |
| DX-8 | doctext.go docxBody | BND | A "Strict Open XML" file gave no text | fixed (low) | internal/doctext/zz_bughunt_r29C_test.go |
| PR-7 | profile importcv.go | STATE | A second degree at the same school was "already in the profile" | fixed (medium) | internal/profile/zz_bughunt_r29C_test.go |
| PR-8 | profile facts.go IsPostgrad | BND | "Ph.D.", "M.A.", "Lisansüstü" were no postgraduate degrees | fixed (low) | internal/profile/zz_bughunt_r29C_test.go |
| PR-9 | profile importcv.go | STATE | The CV in the other language added everything again although translations were confirmed | fixed (medium) | internal/profile/zz_bughunt_r29C_test.go |
| PR-10 | profile importcv.go | CONTRACT | A language level the CV does not state was accepted | fixed (low) | internal/profile/zz_bughunt_r29C_test.go |
| PR-11 | profile importcv.go | BND | A bullet with a word divided at the line end was dropped | fixed (low) | internal/profile/zz_bughunt_r29C_test.go |
| AP-49 | apply cvdata.go | BND | A long summary was printed cut in the middle of a word | fixed (medium) | internal/apply/zz_bughunt_r29C_test.go |
| AP-50 | apply cvdata.go languageLine | BND | "İtalyanca" on the English CV: only a few languages were translated | fixed (low) | internal/apply/zz_bughunt_r29C_test.go |
| AP-51 | apply generate.go Select | ERR | A profile whose jobs have no bullets could get a CV without any job | fixed (low) | internal/apply/zz_bughunt_r29C_test.go |
| AP-52 | apply answers.go | BND | Earliest start 29 June became "from June" | fixed (low) | internal/apply/zz_bughunt_r29C_test.go |
| FE-98 | EmailImportDialog.tsx | STATE | A second mailbox check replaced the found jobs, which are never offered again | fixed (medium) | real app in server mode, before and after |
| FE-99 | ProfilePage.tsx | STATE | Save stayed disabled on the YAML tab after an edit in a form | fixed (medium) | real app in server mode, before and after |
| FE-100 | profile sections.tsx | STATE | Career stage changed to experienced, wanted levels stayed intern and junior | fixed (medium) | real app in server mode, before and after |
| FE-101 | TranslateDialog.tsx | STATE | Escape dropped the paid translations and the edits | fixed (medium) | real app in server mode, before and after |
| FE-102 | InboxPage.tsx | STATE | The filter kept for the way back did not follow the profile | fixed (low) | real app in server mode, before and after |
| FE-103 | InboxPage.tsx | ERR | "No jobs yet" was shown when "Fits me" hid all of them | fixed (low) | real app in server mode, before and after |
| FE-104 | SettingsPage, AutopilotSection, TypstSection | STATE | Texts made by Go stayed in the old language after a switch | fixed (low) | real app in server mode, before and after |
| FE-105 | Onboarding.tsx ProviderSetup | STATE | A second try after a failed test made a second provider | fixed (low) | real app in server mode, before and after |
| FE-106 | Onboarding.tsx PrefsStep | ERR | An unreadable profile gave "Cannot read properties of null" | fixed (low) | real app in server mode, before and after |
| FE-107 | CommandPalette.tsx | STATE | Tab and Enter ran another item than the focused one | fixed (low) | real app in server mode, before and after |
| FE-108 | DataSection.tsx | ERR | A failed backup's error was shown in the reset dialog | fixed (low) | real app in server mode, before and after |
| FE-109 | SettingsPage.tsx, ProgramDetail.tsx | BND | Costs and grades without the number format of the language | fixed (low) | real app in server mode, before and after |
| SR-36 | sources himalayas.go, feed.go | BND | The pay period of Himalayas was ignored: monthly pay was read as yearly, weekly as monthly | fixed (medium) | internal/sources/zz_bughunt_r30C_test.go; period names other than "annual" assumed |
| CO-38 | collect.go fetchOne | BND | With a country filter only the first place of an opening counted: "Singapore / Ankara, Türkiye" was dropped on every run | fixed (medium) | internal/collect/zz_bughunt_r30C_test.go |
| SR-37 | sources recruitee.go | CONTRACT | Further cities of an offer were never shown, so the city filter hid it | fixed (medium) | internal/sources/zz_bughunt_r30C_test.go |
| SR-38 | sources remoteok.go | ERR | An answer without postings counted as a good empty fetch (class of SR-17) | fixed (low) | internal/sources/zz_bughunt_r30C_test.go |
| CO-39 | collect normalize.go | BND | HTML entities stayed in title, company and place ("R&#038;D"), missed keywords and made a second job (class of WF-17) | fixed (low) | internal/collect/zz_bughunt_r30C_test.go |
| SR-39 | sources wholeday.go | BND | A midnight deadline with a space before the offset ended a day early (rest of SR-27) | fixed (low) | internal/sources/zz_bughunt_r30C_test.go |
| SV-25 | services sources_manage.go AddCompany | CONTRACT | A board of the curated list could be added again, so every job came twice | fixed (low) | services/zz_bughunt_r30C_test.go |
| EM-110 | response.go reDetail, reSoftNo, reGoesOn | BND | From EM-109 and EM-99: plain rejections gave nothing beside a detail ("saat 14.00 mülakatınızın sonucu olumsuzdur", "does not include the certificate, so we cannot consider you", a farewell with a link). A plain no to the reader wins over a detail (reAnyway) | fixed (high) | internal/emailimport/testdata/responses_r30.txt, zz_bughunt_r30A_test.go |
| EM-111 | response.go reSoftNo, reDetail | BND | From EM-99: delays ("more applications than expected", "until we receive your documents") were rejections | fixed (medium) | internal/emailimport/testdata/responses_r30.txt, zz_bughunt_r30A_test.go |
| EM-112 | response.go reFarewell | BND | From EM-99: "Kolay gelsin" at the end of a practical mail made a rejection | fixed (medium) | internal/emailimport/testdata/responses_r30.txt, zz_bughunt_r30A_test.go |
| QU-29 | quality.go feeEmployer | BND | From QU-28: a fee warning was lost when the employer pays something else in the same sentence | fixed (medium) | internal/quality/zz_bughunt_r30A_test.go |
| PT-12 | pdftext.go | BND | CVs of pdfLaTeX have no space glyphs: without pdftotext all words ran together. The new walker (walk.go, font.go) keeps the pen position itself | fixed (high) | internal/pdftext/zz_bughunt_r30B_test.go; about 40 PDFs of 12 makers compared with pdftotext |
| PT-13 | pdftext.go | BND | Letters in a second font were split off ("Ayş e Yı ldı rı m"); partly from PT-10 | fixed (medium) | internal/pdftext/zz_bughunt_r30B_test.go; about 40 PDFs of 12 makers compared with pdftotext |
| PT-14 | pdftext.go | BND | Text in form XObjects (opacity in Chrome, MuPDF) was not read | fixed (medium) | internal/pdftext/zz_bughunt_r30B_test.go; about 40 PDFs of 12 makers compared with pdftotext |
| PT-15 | pdftext.go | BND | ActualText was ignored, so "+90" and "10:56" in the font Inter became private-use characters | fixed (low) | internal/pdftext/zz_bughunt_r30B_test.go; about 40 PDFs of 12 makers compared with pdftotext |
| PT-16 | pdftext.go | BND | Content streams without a final newline misplaced the text after them | fixed (low) | internal/pdftext/zz_bughunt_r30B_test.go; about 40 PDFs of 12 makers compared with pdftotext |
| FE-110 | profile sections.tsx | STATE | Career stage back to automatic kept the wanted levels of the old stage | fixed (low) | read, not run |
| TR-2 | tracker ics.go | BND | A time that is midnight UTC (16:00 in Los Angeles) was exported as an all-day event, on the next day in the US; a date without a time became an event at 00:00 | fixed (medium) | internal/tracker/zz_bughunt_r30D_test.go |
| ST-44 | store jobs_csv.go | STATE | The CSV had the posting's deadline although the user had set another (class of ST-31) | fixed (low) | internal/store/zz_bughunt_r30D_test.go |
| ST-45 | store jobs_csv.go | STATE | Merged copies were exported as separate jobs (class of ST-3) | fixed (low) | internal/store/zz_bughunt_r30D_test.go |
| ST-46 | store filter.go FTSQuery | BND | A search for "H&M" or "R&D" matched nearly every posting | fixed (low) | internal/store/zz_bughunt_r30D_test.go |
| FE-111 | inbox useJobs.ts, InboxPage.tsx | STATE | Filter counts and saved views kept the old numbers after jobs were hidden | fixed (low) | real app in server mode, before and after |
| EM-113 | response.go rejectContextWords | BND | "Unfortunately" counted only in mails with a word of an old list that lacked role, vacancy, hiring, eleman and kadro | fixed (medium) | internal/emailimport/testdata/responses_r31.txt, zz_bughunt_r31A_test.go |
| EM-114 | response.go reSoftNo | BND | "Maalesef pozisyon tam zamanlı, sizin için uygun mu?" was a rejection | fixed (medium) | internal/emailimport/testdata/responses_r31.txt, zz_bughunt_r31A_test.go |
| EM-115 | urls.go | CONTRACT | Youthall links in the form of the site (/tr/Employer/title_1330/) were not recognised | fixed (medium) | internal/emailimport/zz_bughunt_r31C_test.go |
| EM-116 | extract.go | BND | Plain-text alerts with a note under the place: every field was shifted by one line | fixed (medium) | internal/emailimport/zz_bughunt_r31C_test.go |
| EM-117 | extract.go | BND | HTML alerts: separators, ratings, cards inside one link and "Hemen Başvur" gave wrong titles, employers and places | fixed (medium) | internal/emailimport/zz_bughunt_r31C_test.go; samples written by hand |
| EM-118 | extract.go | BND | Quoted forwards kept "> "; Outlook links in plain text lost the title | fixed (low) | internal/emailimport/zz_bughunt_r31C_test.go |
| WF-22 | webfetch text.go | BND | ASP.NET pages are one form: "no posting text found" | fixed (medium) | internal/webfetch/zz_bughunt_r31C_test.go |
| WF-23 | webfetch text.go | BND | An empty <main> or a teaser <article> hid the posting | fixed (low) | internal/webfetch/zz_bughunt_r31C_test.go |
| PL-12 | pipeline manual.go | BND | The site logo in the first h1 became the title of every job | fixed (low) | internal/pipeline/zz_bughunt_r31C_test.go |
| ST-47 | store migration 1239 | STATE | From CO-39: at the first refresh after an update, jobs stored with entities ("R&amp;amp;D") lost score and reading, employers lost notes and watchlist entries | fixed (medium) | internal/store/zz_bughunt_r31C_test.go; upgrade from v0.9.2 compared |
| PT-17 | pdftext font.go | BND | LaTeX fonts without Encoding and ToUnicode: "O�ce", wrong dashes and bullets | fixed (medium) | internal/pdftext/zz_bughunt_r31B_test.go |
| PT-18 | pdftext walk.go | BND | LaTeX without T1 fonts draws accents apart: Turkish names were unreadable | fixed (medium) | internal/pdftext/zz_bughunt_r31B_test.go |
| PT-19 | pdftext walk.go | BND | Headings with letter spacing came out as single letters | fixed (medium) | internal/pdftext/zz_bughunt_r31B_test.go |
| PT-20 | pdftext font.go | RES | A small file with a huge ToUnicode map took 3.3 GB | fixed (low) | internal/pdftext/zz_bughunt_r31B_test.go |
| PT-21 | pdftext walk.go | RES | From PT-14: a form that draws itself many times did not end; cancel was checked only between pages | fixed (low) | internal/pdftext/zz_bughunt_r31B_test.go |
| PT-22 | pdftext font.go | BND | From PT-11: a ToUnicode map with an unknown filter made the whole file unreadable | fixed (low) | internal/pdftext/zz_bughunt_r31B_test.go |
| FE-112 | i18n rich.tsx | CONTRACT | "Saved: … ({count} page)" on the export tab | fixed (low) | real app in server mode, before and after |
| FE-113 | Onboarding.tsx FirstJobsStep | STATE | "Your ranked jobs are waiting" although nothing was scored | fixed (low) | real app in server mode, before and after |
| FE-114 | i18n settings, sources, tracker | CONTRACT | Hints that contradict the app: which tasks use which model, an address field that does not exist, a button name | fixed (low) | real app in server mode, before and after |
| SV-26 | internal/i18n; match, autopilot, apply, programs | BND | English plural for one: "1 jobs processed", "1 pages" for every one-page CV | fixed (low) | zz_bughunt_r31D_test.go in match and autopilot, internal/i18n/zz_bughunt_r31m_test.go |
| PR-12 | profile importcv.go | BND | The import review said "devam" in the English interface | fixed (low) | internal/profile/zz_bughunt_r31D_test.go |
| EM-119 | response.go rawBody | BND | From EM-117: a response mail that is one large link (or has an <a> never closed) was read only up to its first line | fixed (high) | internal/emailimport/zz_bughunt_r32A_test.go |
| EM-120 | extract.go cardLines | BND | From EM-117: "Nurse<br>(m/f/d)" split into title and employer; separators in their own cell swapped the fields | fixed (medium) | internal/emailimport/zz_bughunt_r32A_test.go |
| EM-121 | extract.go fromItems | BND | From EM-116: a greeting right above the posting became its title | fixed (low) | internal/emailimport/zz_bughunt_r32A_test.go |
| EM-122 | response.go reSoftNo | BND | From EM-113 and EM-114: "kadrolu tam zamanlı değil ... uygun mu?" was a rejection, "feedback was not good" none | fixed (medium) | internal/emailimport/zz_bughunt_r32A_test.go |
| AP-53 | apply answers.go | BND | "Seyahat engeliniz var mı?" -> "Hayır" was used as the answer to "can you travel?" (also shifts, relocation) | fixed (medium) | zz_bughunt_r32B_test.go in internal/apply |
| AP-54 | apply answers.go | BND | The last or present salary was given as the expected one | fixed (medium) | zz_bughunt_r32B_test.go in internal/apply |
| AP-55 | apply answers.go | BND | "Haftada kaç gün müsaitsiniz?" and interview times got the start date answer | fixed (low) | zz_bughunt_r32B_test.go in internal/apply |
| AP-56 | apply answers.go matchBank | CONTRACT | With both languages in the answer bank an English form could get the Turkish answer | fixed (medium) | zz_bughunt_r32B_test.go in internal/apply |
| AP-57 | apply answers.go, profile normalize.go | BND | A forklift licence alone answered "Yes, I hold a driving licence"; "B sınıfı sınıfı" | fixed (medium) | zz_bughunt_r32B_test.go in internal/apply and internal/profile |
| AP-58 | apply answers.go, generate.go | STATE | A start date in the past was still offered in forms and letters | fixed (medium) | zz_bughunt_r32B_test.go in internal/apply |
| AP-59 | apply validate.go hasInflation | BND | "Satış Uzmanı" and "yönetiyorum" did not support "expert" and "Managed" | fixed (low) | zz_bughunt_r32B_test.go in internal/apply |
| PR-13 | profile translate.go | CONTRACT | One-word skills ("Muhasebe") counted as technology names: never offered for translation, Turkish on the English CV | fixed (medium) | zz_bughunt_r32B_test.go in internal/profile |
| AP-60 | apply lexicon.go IsBuiltinTech | CONTRACT | "Excel" and "SAP" always counted as not translated | fixed (low) | zz_bughunt_r32B_test.go in internal/apply |
| IS-2 | insights skills.go | CONTRACT | A skill with a translation was "missing" for postings in the other language | fixed (medium) | zz_bughunt_r32B_test.go in internal/insights |
| MT-48 | roles.go | BND | Common titles in a wrong category (Güvenlik Personeli, Acil Tıp Teknisyeni, Müşteri Danışmanı, Shop Assistant ...), so the role filter hid them | fixed (medium) | zz_bughunt_r32B_test.go in internal/roles; 531 titles compared |
| IV-7 | interview.go Feedback | BND | "In 5 years" was an unsupported number in the answer to a question about 5 years | fixed (low) | zz_bughunt_r32B_test.go in internal/interview |
| FE-115 | lib/stage.ts | STATE | The interface derived the career stage in another way than profile.Stage: new graduates had no programmes screen, some employed people the student one | fixed (medium) | real app in server mode, before and after; 8 profiles |
| FE-116 | lib/format.ts, JobDetail, ApplicationsPage, TrackingBox | BND | East of Turkey a deadline without a time was shown one day late | fixed (low) | real app in server mode, before and after |
| FE-117 | lib/format.ts relativeTime | BND | "dün" for the day before yesterday: rounded periods of 24 hours | fixed (low) | real app in server mode, before and after |
| FE-118 | fields.tsx NumberInput, MatchSettings, AutopilotSection, ProviderForm | ERR | A decimal in a whole-number field: save refused with a raw JSON error | fixed (low) | real app in server mode, before and after; autopilot and provider form by reading |
| FE-119 | fields.tsx TagsInput | STATE | Save stayed disabled until the list field lost focus | fixed (low) | real app in server mode, before and after |
| FE-120 | CommandPalette.tsx | BND | Arrow down while jobs were loading left no row selected | fixed (low) | real app in server mode, before and after |
| ST-48 | store migrations 1239, 1240 | STATE | From ST-47: 1239 cleaned the names but not the search index, "R&D" and "H&M" found none of the older jobs | fixed (medium) | zz_bughunt_r32C_test.go in internal/store |
| PL-13 | pipeline.go process, match engine.go rerank | ERR | Database locked by another program when an answer arrived: the item stayed "running", progress never ended and the autopilot waited until a restart | fixed (medium) | zz_bughunt_r32C_test.go in services |
| ST-49 | store llmstore.go claim | STATE | A retry saved while the clock was ahead waited until that date | fixed (low) | zz_bughunt_r32C_test.go in internal/store |
| PG-16 | programs check.go Run | STATE | A check saved with a future date stopped further checks (class of CO-35) | fixed (low) | zz_bughunt_r32C_test.go in internal/programs |
| LM-15 | llm manager.go get | ERR | Any failed database read was "provider not found", a permanent error | fixed (low) | zz_bughunt_r32C_test.go in services |
| AP-61 | apply answers.go isDrivingLicence | BND | From AP-57: an operator or forklift licence with a class letter answered "Yes, I hold a driving licence" | fixed (medium) | zz_bughunt_r33A_test.go in internal/apply |
| EM-123 | extract.go fromItems | BND | From EM-121: a title ending in a stop or "!" ("Satış Müdür Yrd.") was dropped as a greeting | fixed (medium) | zz_bughunt_r33A_test.go in internal/emailimport |
| EM-124 | response.go reSoftNo | BND | From EM-122: "kadromuz için tam aradığımız" counted as fully staffed; "Kadrolarımız tam" and "bulmamaktayız" no longer | fixed (medium) | zz_bughunt_r33A_test.go in internal/emailimport |
| AP-62 | apply answers.go matchBank | BND | From AP-55: a question about the days per week and the start lost its bank entry | fixed (low) | zz_bughunt_r33A_test.go in internal/apply |
| AP-63 | apply answers.go englishQuestion | BND | AP-56 was incomplete: "İş için ..." counted as English, "Salary expectation" as Turkish | fixed (medium) | zz_bughunt_r33A_test.go in internal/apply |
| MT-49 | roles.go | BND | From MT-48: "customer care" came before the profession; support workers with a word in front stayed manufacturing | fixed (low) | zz_bughunt_r33A_test.go in internal/roles |
| LM-16 | llm cli.go run | ERR | Started from Finder, programs that are scripts for node (npm, Homebrew) failed at every call: PATH without node | fixed (medium) | zz_bughunt_r33B_test.go in internal/llm; fake scripts, no Mac |
| LM-17 | llm cli.go runClaude, cli_more.go runAgy | CONTRACT | Windows with an npm .cmd: cmd.exe cut the prompt and the schema | fixed (medium) | zz_bughunt_r33B_test.go in internal/llm; cmd.exe itself not run |
| LM-18 | llm openai.go | ERR | Reasoning models behind Azure or a gateway refuse max_tokens or a temperature: every request failed | fixed (medium) | zz_bughunt_r33B_test.go in internal/llm; provider texts from memory |
| SEC-17 | llm openai.go | SEC | OPENAI_ORG_ID, OPENAI_PROJECT_ID and OPENAI_CUSTOM_HEADERS of the environment were sent to every provider | fixed (low) | zz_bughunt_r33B_test.go in internal/llm |
| LM-19 | llm presets.go | CONTRACT | Estimated cost of newer Claude models up to 8 times too high; ":free" models had a cost | fixed (low) | zz_bughunt_r33B_test.go in internal/llm |
| LM-20 | llm cli.go, cli_more.go | CONTRACT | With two models in one run a random one was stored as the author | fixed (low) | zz_bughunt_r33B_test.go in internal/llm |
| SEC-18 | webfetch fetch.go publicHost | SEC | Hex forms of an address passed the check for private hosts | fixed (low) | zz_bughunt_r33B_test.go in internal/webfetch |
| WF-24 | webfetch text.go tidy | BND | A long page was cut inside a letter | fixed (low) | zz_bughunt_r33B_test.go in internal/webfetch |
| CO-40 | collect normalize.go countryIn | BND | "Remote · USA" had no country and passed the filter for foreign remote jobs (rest of CO-32) | fixed (medium) | zz_bughunt_r33C_test.go in internal/collect |
| CO-41 | collect collect.go Dedup | STATE | An opening listed once per town kept only the first town | fixed (medium) | zz_bughunt_r33C_test.go in internal/collect |
| SA-50 | salary.go joinsWithPeriods | BND | "$16.90/hr. - $19.50/hr." lost the upper end | fixed (medium) | zz_bughunt_r33C_test.go in internal/salary |
| SA-51 | salary.go isRange | BND | "Net 42.000 TL / Brüt 55.000 TL" became a range | fixed (low) | zz_bughunt_r33C_test.go in internal/salary; 3,335 texts compared |
| SR-40 | sources lever.go, feed.go, webfetch jsonld.go | CONTRACT | Hourly pay with three decimals was read as thousands | fixed (low) | zz_bughunt_r33C_test.go in internal/sources and internal/webfetch |
| CO-42 | collect normalize.go countryAfter | BND | "Dublin, OH" and "London, ON" were Ireland and Great Britain | fixed (low) | zz_bughunt_r33C_test.go in internal/collect |
| SR-41 | sources decl_fetch.go | BND | "Home office" was on site | fixed (low) | zz_bughunt_r33C_test.go in internal/sources |
| PR-14 | profile normalize.go, validate.go | STATE | Data loss: a project, language, certificate or licence whose name was cleared was deleted at "Saved" with all its bullets | fixed (high) | zz_bughunt_r33D_test.go in internal/profile |
| PR-15 | services profile.go, profile i18n.go | STATE | After a label changed, its confirmed translation stayed: the English CV showed the old job title | fixed (medium) | zz_bughunt_r33D_test.go in services and internal/profile |
| EM-125 | imap.go | RES | A server silent after its STARTTLS greeting held the mail check without end | fixed (low) | zz_bughunt_r33D_test.go in internal/emailimport |
| AP-64 | apply extras.go LangVariant | CONTRACT | The export tab counted technology names as labels without translation | fixed (low) | zz_bughunt_r33D_test.go in internal/apply |
| FE-121 | EmailImportDialog.tsx | ERR | A decimal port gave a raw JSON error (missed in FE-118) | fixed (low) | real app in server mode, before and after |
| SA-52 | salary.go isRange | BND | From SA-51: a net range followed by a gross range lost its lower end | fixed (medium) | zz_bughunt_r34A_test.go in internal/salary |
| EM-126 | response.go reSoftNo | BND | From EM-124: "Maalesef kadromuz şu an tam, ilginiz için teşekkürler" was no rejection | fixed (medium) | zz_bughunt_r34A_test.go in internal/emailimport |
| EM-127 | extract.go reIntro | BND | From EM-123: "Aramanıza uygun yeni ilanlar var!" right above a posting became its title | fixed (medium) | zz_bughunt_r34A_test.go in internal/emailimport |
| PR-16 | profile i18n.go DropStaleLabels | STATE | PR-15 was incomplete: a cleared label kept its translation, the English CV went on showing it | fixed (medium) | zz_bughunt_r34A_test.go in internal/profile |
| CO-43 | collect.go Dedup, prompts, JobDetail | RES | From CO-41: an opening in hundreds of towns filled every prompt and was scored again for each town that changed; quadratic merge | fixed (low) | zz_bughunt_r34A_test.go in internal/match; 3,000 towns 2.1 s -> 0.12 s |
| AP-65 | apply generate.go Select | STATE | A job without bullets that the model did not list was missing from the CV without a word, and could not be added (rest of AP-51) | fixed (medium) | zz_bughunt_r34B_test.go in internal/apply |
| PR-17 | profile stage.go, lib/stage.ts | BND | Untyped and freelance work never counted: a cook with 12 years became a new graduate, without summary and with junior levels only | fixed (medium) | zz_bughunt_r34B_test.go in internal/profile |
| PR-18 | profile importcv.go ApplyImport | STATE | An imported newer job went below the older ones; the CV prints that order | fixed (medium) | zz_bughunt_r34B_test.go in internal/profile |
| AP-66 | apply generate.go letterFacts | CONTRACT | Letters and answers did not know jobs without bullets and the chosen certificates | fixed (low) | zz_bughunt_r34B_test.go in internal/apply |
| AP-67 | apply cvdata.go, profile facts.go | BND | A job without a position printed as ", Company" | fixed (low) | zz_bughunt_r34B_test.go in internal/apply |
| AP-68 | apply cvdata.go skillGroupLabel | BND | A skill group "Diller" with German and Arabic became "Programming Languages" | fixed (low) | zz_bughunt_r34B_test.go in internal/apply |
| AP-69 | apply ats.go | CONTRACT | The check said "no garbled characters" while emoji and Word bullets print as boxes | fixed (low) | zz_bughunt_r34B_test.go in internal/apply |
| FE-122 | i18n profile | CONTRACT | The end date of a project did not say that empty means ongoing | fixed (low) | by reading |
| MT-50 | match filters.go checkLocation | BND | A preferred city written like an address ("Kadıköy / İstanbul", taken from the CV by the wizard) excluded the postings of the own city | fixed (high) | zz_bughunt_r34C_test.go in internal/match |
| MT-51 | match filters.go cityAliases | BND | Everyday names (Urfa, Antep, İzmit, Adapazarı ...) excluded the postings with the official one (class of MT-39) | fixed (medium) | zz_bughunt_r34C_test.go in internal/match |
| TR-3 | remind.go CandidatesIn | BND | A date without a time counted as past from midnight and its last reminder fell into the quiet hours: often no reminder | fixed (medium) | zz_bughunt_r34C_test.go in internal/remind |
| SV-27 | autopilot.go, services sources.go and programs.go, main.go | CONTRACT | Autopilot, watchlist and program notifications ignored the quiet hours | fixed (medium) | zz_bughunt_r34C_test.go in internal/autopilot, internal/programs and services |
| SV-28 | services sources.go notifyWatchedJobs | STATE | A watchlist notice that failed was forgotten at a restart | fixed (medium) | zz_bughunt_r34C_test.go in services |
| PG-17 | programs check.go SendReminders | ERR | A notice of an opening that could not be shown was tried again only 20 hours later | fixed (low) | zz_bughunt_r34C_test.go in internal/programs |
| AU-17 | autopilot funnel.go KeywordScore | BND | A profile with one term needed two hits: jobs dropped for good | fixed (low) | zz_bughunt_r34C_test.go in internal/autopilot |
| AU-18 | autopilot.go afterRerank | STATE | An exclusion of an older profile plus Stop skipped the job for good (class of AU-13) | fixed (low) | zz_bughunt_r34C_test.go in internal/autopilot |
| AP-70 | apply engine.go, extras.go | CONTRACT | A package in the language of the profile asked to translate labels, and that added nothing | fixed (medium) | zz_bughunt_r34D_test.go in internal/apply |
| MT-52 | MatchBar.tsx, services match.go, store match.go | STATE | "Match again" reached only the jobs of the current list, the count of the banner never went away | fixed (medium) | zz_bughunt_r34D_test.go in internal/store |
| MT-53 | match filters.go checkRole | CONTRACT | The reason named the internal code of the role category | fixed (low) | zz_bughunt_r34D_test.go in internal/match |
| LM-21 | i18n messages_llm.go | CONTRACT | Two provider names stayed Turkish in the English interface | fixed (low) | zz_bughunt_r34D_test.go in internal/llm |
| IV-8 | interview.go, profile facts.go | CONTRACT | Interview preparation showed facts with Turkish words in the English interface | fixed (low) | zz_bughunt_r34D_test.go in internal/profile |
| MT-54 | match filters.go cityParts | BND | From MT-50: the region behind a city counted as a wanted place ("Austin, Texas" let Houston through) | fixed (medium) | zz_bughunt_r35A_test.go in internal/match |
| MT-55 | match filters.go cityParts | BND | MT-50 was incomplete: "Kadıköy İstanbul", "Kadıköy-İstanbul", "Berlin or remote" still excluded the own city | fixed (medium) | zz_bughunt_r35A_test.go in internal/match |
| PR-19 | profile stage.go, lib/stage.ts | BND | From PR-17: jobs side by side counted twice, a contract up to its end in the future: a new graduate became experienced | fixed (low) | zz_bughunt_r35A_test.go in internal/profile; 5,000 profiles, Go against TypeScript |
| SV-29 | services sources.go | STATE | From SV-28: postings of months ago were announced as new once notifications worked | fixed (low) | zz_bughunt_r35A_test.go in services |
| TR-4 | remind.go | BND | From TR-3: "23 hours left" for the next day when summer time begins | fixed (low) | zz_bughunt_r35A_test.go in internal/remind |
| TR-5 | remind.go | BND | A deadline without a time named the next day in reminders east of Turkey (class of FE-116) | fixed (low) | zz_bughunt_r35A_test.go in internal/remind |
| PL-14 | pipeline extract.go BuildPatch | BND | "Son başvuru: 15 Ocak" got a year made up by the model: the job counted as expired | fixed (medium) | internal/pipeline/zz_bughunt_r35B_test.go |
| ST-50 | store jobs.go upsertJob | STATE | The employer rewrote the text: deadline, work mode and pay read from the old text stayed for good | fixed (medium) | internal/pipeline/zz_bughunt_r35B_test.go |
| PL-15 | pipeline extract.go BuildPatch | CONTRACT | "Istanbul" and "München" of the model were other cities than those of the boards in the filter | fixed (low) | internal/pipeline/zz_bughunt_r35B_test.go |
| EM-128 | services email.go CheckResponses | STATE | A mail that names another job of the employer moved the one that was still open: a second rejection for "Nurse" rejected "Cook" | fixed (high) | zz_bughunt_r35C_test.go in services |
| EM-129 | services email.go, store email_responses.go | CONTRACT | Jobs of platforms (SecretCV, İŞKUR, eleman.net links) matched every mail of the platform: a rejection of another employer rejected them | fixed (high) | zz_bughunt_r35C_test.go in services |
| EM-130 | services email.go CheckResponses | BND | One check read 100 mails, oldest first: in a full mailbox the new invitation came hours or days later | fixed (medium) | zz_bughunt_r35C_test.go in services |
| QU-30 | quality.go getRich | BND | "No experience needed ... $18/hr" was suspicious and hidden | fixed (medium) | zz_bughunt_r35C_test.go in internal/quality |
| PR-20 | profile importcv.go sameName | STATE | A name inside a word of another one was the same project ("Shop", "Workshop Planner") | fixed (low) | zz_bughunt_r35C_test.go in internal/profile |
| FE-123 | TrackingBox.tsx, InboxPage.tsx, JobDetail.tsx | STATE | Notes lost while typing when a background fetch closed the open job | fixed (medium) | real app in server mode, before and after |
| FE-124 | InterviewDialog.tsx | STATE | A running generation was forgotten after opening another job | fixed (low) | real app in server mode, before and after |
| FE-125 | InboxPage.tsx, useJobs.ts | STATE | A new search opened in the middle of the list | fixed (low) | real app in server mode, before and after |
| FE-126 | ui/dialog.tsx, InboxPage.tsx | STATE | A dialog left open on another screen blocked the keys of the inbox | fixed (low) | real app in server mode, before and after |
| FE-127 | ui/dialog.tsx | STATE | One Escape closed two dialogs (class of FE-31) | fixed (low) | real app in server mode, before and after |
| FE-128 | TranslateDialog.tsx | ERR | A translation that failed after closing the dialog was never told (class of FE-86) | fixed (low) | real app in server mode, before and after |
| QU-31 | quality.go getRich | BND | From QU-30: "Earn $500 per day online!" and "No experience needed! Earn $1,500/week" were no longer suspicious | fixed (medium) | zz_bughunt_r36A_test.go in internal/quality |
| MT-56 | match filters.go cityParts | BND | From MT-54: of a list in one entry ("İstanbul, Yalova") only the first city counted | fixed (low) | zz_bughunt_r36A_test.go in internal/match; 56,000 place texts compared |
| SA-53 | salary.go | BND | A currency without a space: "35.000USD" was lira, "40binTL" was not read (migration 1242) | fixed (medium) | zz_bughunt_r36B_test.go in internal/salary; property test |
| ST-51 | store jobs.go keepEmployerPosting | STATE | A feed copy replaced the work mode and employment type of the own posting of the employer, depending on the order of fetching | fixed (medium) | zz_bughunt_r36B_test.go in internal/store; property test |
| AP-71 | apply validate.go | BND | An invented employer at the start of a Turkish sentence ("Amazon'da ...") was not flagged | fixed (low) | zz_bughunt_r36B_test.go in internal/apply |
| PR-21 | profile normalize.go | STATE | From AP-57: "B sınıfı" was rewritten on load, so after the update every score and package counted as outdated (paid runs) | fixed (medium) | zz_bughunt_r36C_test.go in internal/profile; data of v0.9.2 compared |
| ST-52 | store migration 1241 | STATE | Old jobs and saved views with the country "UK" missed in the filters, since it is "GB" | fixed (low) | zz_bughunt_r36C_test.go in internal/store |
| BK-20 | backup.go ApplyPending | RES | What a backup leaves when the app stops in the middle stayed for good (a copy of the database) | fixed (low) | zz_bughunt_r36C_test.go in internal/backup |
| SV-30 | services profile.go Get | STATE | profile.yaml edited outside the app: old scores counted as current until a restart | fixed (low) | zz_bughunt_r36C_test.go in services |
| FE-129 | ProfilePage.tsx | STATE | Same trigger: the next save of the form undid the outside edit | fixed (low) | by reading |
| FE-130 | Onboarding.tsx | STATE | Continue during the analysis of the CV threw the proposal away | fixed (low) | real app in server mode, before and after |
| FE-131 | App.tsx, InboxPage, TodayPage, TrackerPage | STATE | Counts of saved views stale up to a minute after scoring and changes on other screens | fixed (low) | real app in server mode, before and after |
| FE-132 | ProgramsPage.tsx, ProgramDetail.tsx | STATE | The busy state of one programme disabled the buttons of another | fixed (low) | real app in server mode, before and after |
| FE-133 | ProgramsPage.tsx | STATE | A late deletion closed the panel of another programme | fixed (low) | real app in server mode, before and after |
| FE-134 | ProgramsPage.tsx | ERR | "Loading" stayed beside the error | fixed (low) | real app in server mode, before and after |
| FE-135 | ExtractBar.tsx, MatchBar.tsx | STATE | The timer of an old message cleared a newer one | fixed (low) | real app in server mode, before and after |
| AP-72 | apply validate.go numbersIn | BND | "Bilkent'ten mezun oldum": the Turkish suffix was read as the English number ten and flagged as invented | fixed (medium) | zz_bughunt_r37A_test.go in internal/apply |
| MT-57 | match filters.go cityParts | BND | From MT-56: a work mode behind a preferred city ("İstanbul - hibrit") counted as a place and let hybrid jobs of other cities through | fixed (low) | zz_bughunt_r37A_test.go in internal/match; 42,000 place texts compared |
| QU-32 | quality.go getRich | BND | From QU-31: "earn $20 per hour online" (a tutor) became suspicious | fixed (low) | zz_bughunt_r37A_test.go in internal/quality |
| EM-131 | services email.go, store email_responses.go | STATE | A mail about a job that already had its answer moved another open job of that employer | fixed (high) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| EM-132 | services email.go companyTargets | STATE | Namesakes: a mail of "Globex Foods" moved the job at "Globex" | fixed (high) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| EM-133 | services email.go otherWork | STATE | A rejection for a job never entered rejected the only open job of the employer, in another field of work | fixed (high) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| EM-134 | services email.go checkResponsesOnce | STATE | Own sent mails in a folder with all mails moved the job to interview or offer | fixed (medium) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| EM-135 | emailimport response.go JobBoardDomains, services email.go | CONTRACT | A link on a public portal (trac.jobs, kariyerkapisi.gov.tr) made mails of other employers there match the job | fixed (medium) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| PL-16 | pipeline emailadd.go AddEmailJob | STATE | Two alert postings with one employer and title but an unknown place became one job; the second replaced link and text of the first | fixed (medium) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| EM-136 | emailimport response.go companyHints | BND | A subject that ends in a title ran into the name of the employer in the first line | fixed (low) | zz_bughunt_r37B_test.go in services (model of 5 to 40 applications and 10 to 70 mails, 700 seeds) |
| TR-6 | model.go DeadlineIn; tracker, remind, filters, market, digest, time.ts, TodayPage | BND | A deadline without a time was the end of the day in Turkey in every time zone: a day late in Baku, passed in the afternoon in New York | fixed (medium) | zz_bughunt_r37C_test.go in five packages |
| PR-22 | services profile.go suggestPrefs, Onboarding.tsx | CONTRACT | The first run never asked for the home country: everybody lived in Turkey, remote jobs of the own country were excluded | fixed (medium) | zz_bughunt_r37C_test.go in services; the field in the wizard was type-checked only |
| LM-22 | llm cli.go Complete | SEC | Model names given to a batch file (Windows) were not checked | fixed (medium) | zz_bughunt_r37C_test.go in internal/llm; not tried on Windows |
| SV-31 | main.go dataDir, fsx PrivateDir | SEC | The data folder was readable for other users of the computer | fixed (low) | zz_bughunt_r37C_test.go in internal/fsx |
| ST-53 | store filter.go remoteOpenSQL | CONTRACT | Country names were found inside words ("India" in "Indiana") | fixed (low) | zz_bughunt_r37C_test.go in internal/store |
| AP-73 | services apply.go RevealFolder | CONTRACT | Windows: "Show in folder" with a space in the path quoted the whole argument | fixed (low) | zz_bughunt_r37D_test.go in internal/procutil; the effect in Explorer not tried |
| IN-7 | insights company.go, interview.go | STATE | A company whose source is switched off lost its website on the card and in the interview preparation | fixed (low) | zz_bughunt_r37D_test.go in internal/insights and internal/interview |
| DX-9 | README.md | CONTRACT | The privacy text left out the update check and the mailbox | fixed (low) | docs |
| EM-137 | services email.go titlesIn | STATE | From EM-131: a tracked title with a place or contract at its end ("... (Remote)") that the mail leaves out: a shorter title of the same employer was moved | fixed (high) | zz_bughunt_r38A_test.go in services |
| EM-138 | services email.go companyTargets | STATE | From EM-132: one employer under its brand and its legal name ("Acme", "Acme A.Ş."): the wrong job was moved, or none | fixed (high) | zz_bughunt_r38A_test.go in services |
| EM-139 | services email.go otherWork | STATE | From EM-133: an English mail about a sales job tracked in Turkish was not assigned | fixed (medium) | zz_bughunt_r38A_test.go in services |
| EM-140 | services email.go checkResponsesOnce | PERF | From EM-131: a scan of all jobs for each matched mail (8.8 s for 200 mails, now 1.6 s) | fixed (low) | measured |
| ST-54 | store filter.go Places, InboxPage.tsx | CONTRACT | "Fits me" (on by default) compared cities as written: "Köln", "Londra", "Kadıköy / İstanbul" hid the jobs of the own city, and jobs without a city | fixed (high) | zz_bughunt_r38B_test.go in internal/store and services (model of people and postings); one rule for inbox and match since |
| CO-44 | collect normalize.go ClassifySeniority | BND | "Staff Nurse", "Kitchen Staff" were senior, "Yönetici Adayı" a manager: excluded for beginners (migration 1243) | fixed (high) | zz_bughunt_r38B_test.go in internal/collect and internal/store |
| FE-136 | InboxPage.tsx fitFields | CONTRACT | No wanted city and "open to remote work": "Fits me" showed remote jobs only | fixed (medium) | zz_bughunt_r38B_test.go in services (copy of the function) |
| ST-55 | store jobs.go upsertJob | STATE | An opening published again as a new posting kept the deadline and pay of the old one and counted as closed | fixed (medium) | zz_bughunt_r38B_test.go in internal/store; model of the pool in internal/collect |
| AP-74 | autopilot.go, match engine.go prefilter | BND | A Turkish profile and an English posting of the same work share no word: skipped for good, no pre-score | fixed (medium) | zz_bughunt_r38B_test.go in internal/autopilot and services |
| CO-45 | collect.go Dedup | BND | Two postings of one opening: the first deadline counted, not the later one | fixed (medium) | zz_bughunt_r38B_test.go in internal/collect |
| MT-58 | match filters.go checkLocation | BND | A remote job tied to a wanted city abroad was excluded, the on-site one passed | fixed (low) | zz_bughunt_r38B_test.go in services |
| PR-23 | profile importcv.go | BND | CV import: places and certificates with three letters ("Van", "PMP") were dropped as not proven | fixed (medium) | zz_bughunt_r38C_test.go in internal/profile |
| PR-24 | profile importcv.go | BND | CV import: dates such as "03/2019" vanished; a job without its end date became the current one | fixed (medium) | zz_bughunt_r38C_test.go in internal/profile |
| PR-25 | profile importcv.go | CONTRACT | CV import: a month the CV does not state was saved | fixed (low) | zz_bughunt_r38C_test.go in internal/profile |
| PR-26 | profile importcv.go | STATE | A newer CV of somebody who left a job never closed the entry | fixed (medium) | zz_bughunt_r38C_test.go in internal/profile |
| AP-75 | apply corpus.go, validate.go, interview.go | BND | True lengths of time ("seven years", "over 10 years") were invented numbers; an interview preparation failed for it | fixed (medium) | zz_bughunt_r38C_test.go in internal/apply and internal/interview |
| AP-76 | apply validate.go | CONTRACT | An invented spoken language ("fluent in French") had no flag | fixed (medium) | zz_bughunt_r38C_test.go in internal/apply |
| AP-77 | apply generate.go cleanLine | BND | Bold marks of the model stayed in the CV and the letter | fixed (low) | zz_bughunt_r38C_test.go in internal/apply |
| AP-78 | apply answers.go | CONTRACT | An expired driving licence was answered with yes | fixed (medium) | zz_bughunt_r38C_test.go in internal/apply |
| AP-79 | apply validate.go | BND | The greeting "Sayın ... Yetkilileri" was an invented name | fixed (low) | zz_bughunt_r38C_test.go in internal/apply |
| IV-9 | interview.go Feedback | CONTRACT | The start date, notice period and pay of the profile were "not in your profile" | fixed (low) | by reading |
| ST-56 | store match.go UnscoredIDs | STATE | After a run without a working provider the jobs were never offered for scoring again | fixed (medium) | zz_bughunt_r38D_test.go in internal/store |
| FE-137 | dialog.tsx, confirm.tsx, CommandPalette.tsx, Onboarding.tsx (lib/modalFocus.ts) | STATE | Keyboard: the focus did not move into dialogs, left them with Tab and was lost on closing | fixed (medium) | real app, 17 dialogs before and after |
| MT-59 | match filters.go checkLocation | BND | An on-site job abroad in an unknown city counted as "no city" and was scored | fixed (medium) | zz_bughunt_r38D_test.go in internal/match; model in services extended |
| CO-46 | collect normalize.go knownCities | BND | "Köln" was unknown | fixed (low) | zz_bughunt_r38D_test.go in internal/collect |
| FE-138 | toast.tsx, App.tsx | STATE | A message covered the button of the wizard in a narrow window | fixed (low) | real app |
| FE-139 | useBackgroundToasts.ts | ERR | A failed scoring run said "2 errors" without the reason | fixed (low) | real app |
| FE-140 | i18n today.ts | CONTRACT | Before scoring, the jobs to be checked were called "filtered out" | fixed (low) | real app |
| SR-42 | sources decl.go | CONTRACT | An own source without a description got an English note | fixed (low) | zz_bughunt_r38D_test.go in internal/sources |
| FE-141 | tracker TableView.tsx | CONTRACT | Rows could not be opened with the keyboard | fixed (low) | real app |
| SR-43 | sources kariyernet, iskur | BND | A date-only deadline is stored as 23:59:00, not as the end of the day (TR-6): east of Turkey the next day. A change alters the keys of reminders | open (low) | by reading |
| FE-142 | InboxPage.tsx toggleIn | STATE | From ST-54: switching off the last city of "Fits me" left only postings without a city | fixed (medium) | real app, before and after |
| CO-47 | collect normalize.go reSeniority | BND | From CO-44: "Software Engineer, Staff", "Staff+ Engineer" lost their level | fixed (low) | zz_bughunt_r39A_test.go in internal/collect |
| ST-57 | store migration 1243 | STATE | From CO-44: levels emptied by the migration were not read again when the board answered "not modified" | fixed (low) | zz_bughunt_r39A_test.go in internal/store |
| MT-60 | match filters.go PlaceCountry | BND | From MT-59: "Manchester", "London" of somebody in the USA or Canada counted as the city abroad | fixed (low) | zz_bughunt_r39A_test.go in internal/match; 70,560 combinations compared |
| ST-58 | store filter.go Places | PERF | From ST-54: five wanted cities with 50,000 jobs took 3.2 s, now 0.8 s | fixed (low) | measured; zz_bughunt_r39A_test.go in internal/store |
| PR-27 | profile importcv.go | STATE | From PR-26: a promotion, a second season or an exchange year offered to end the current job or study | fixed (medium) | zz_bughunt_r39B_test.go in internal/profile |
| PR-28 | profile importcv.go monthInCV, isoDate | BND | From PR-24 and PR-25: "09 2018" lost its month; "2019 - Present" was an end | fixed (low) | zz_bughunt_r39B_test.go in internal/profile |
| AP-80 | apply validate.go hasLanguage | BND | From AP-76: "French customers" was invented although the profile names France | fixed (medium) | zz_bughunt_r39B_test.go in internal/apply |
| AP-81 | apply corpus.go WithoutYears | BND | From AP-75: "5 yıldızlı otel" and "%5 yıllık artış" passed as a length of time | fixed (low) | zz_bughunt_r39B_test.go in internal/apply |
| QU-33 | quality duplicates.go | BND | Openings that share the text of the employer (senior and junior, two branches) were one job on several sources | fixed (medium) | zz_bughunt_r39B_test.go in internal/quality |
| QU-34 | quality duplicates.go | BND | "Koch (m/w/d)" and "Koch" were not duplicates | fixed (low) | zz_bughunt_r39B_test.go in internal/quality |
| QU-35 | quality.go | BND | Duties about fees ("üyelik bedeli ve aidat tahsil etmek") were suspicious and hidden | fixed (medium) | zz_bughunt_r39B_test.go in internal/quality; model of honest and fraud postings in internal/pipeline |
| PL-17 | pipeline extract.go BuildPatch | BND | A city "Remote" or "Hibrit" of the model was stored as a place | fixed (low) | zz_bughunt_r39B_test.go in internal/pipeline |
| AU-19 | autopilot.go | STATE | A waiting job whose board once answered with nothing was skipped or not announced for good | fixed (medium) | zz_bughunt_r39C_test.go in internal/autopilot (weeks with a fake clock) |
| CO-48 | collect scheduler.go | STATE | A scheduled refresh without network counted as done: offline each morning meant no refresh at all | fixed (medium) | zz_bughunt_r39C_test.go in internal/collect |
| PG-18 | programs check.go notifyOpen | STATE | A second opening in the same year is not announced: the same as PG-15 | fixed with PG-15 (2026-12-24, owner: every opening) | zz_bughunt_r39C_test.go in internal/programs now asserts per-opening notification |
| SV-32 | services sources.go ServiceStartup | STATE | The first fetch cut short: with a schedule no full refresh ever followed | fixed (low) | zz_bughunt_r39C_test.go in services |
| SV-33 | services update.go | ERR | A start without network used up the update check of the day | fixed (low) | zz_bughunt_r39C_test.go in services |
| SV-34 | services sources.go | CONC | Two overlapping fetches and the app closed: jobs of watched employers were not announced | fixed (low) | zz_bughunt_r39C_test.go in services |
| PG-19 | programs estimate.go NextWindow | STATE | A stated date of next year lost against the estimate of this year | fixed (medium) | zz_bughunt_r39D_test.go in internal/programs |
| CO-49 | collect.go fetchOne | STATE | A keyword or country filter on a source closed jobs the user had applied to | fixed (medium) | zz_bughunt_r39D_test.go in internal/collect |
| TY-2 | typst cv.typ | BND | A name ending in right-to-left script tore the dates apart | fixed (low) | zz_bughunt_r39D_test.go in internal/typst |
| FE-143 | SavedViewsNav.tsx | STATE | The keyboard focus was lost after renaming or deleting a view | fixed (low) | real app |
| FE-144 | PlansTab.tsx | STATE | Ticking a task lost the keyboard focus | fixed (low) | real app |
| SV-35 | services sources.go watch notices | STATE | A new job of a watched employer first seen in quiet hours, gone at their end and back later is not announced (three rare things together) | open (low) | by reading |
| QU-36 | quality.go | BND | From QU-35: fees before the start ("Eğitim ücreti alınır, sonra işe başlamak") counted as duties and were no longer suspicious | fixed (medium) | zz_bughunt_r40A_test.go in internal/quality |
| CO-50 | collect normalize.go | BND | From CO-47: "Member of Technical Staff, Software Engineer" was senior | fixed (medium) | zz_bughunt_r40A_test.go in internal/collect |
| QU-37 | quality duplicates.go | BND | From QU-33: copies that differ by the city of the job or a remark in the middle were no longer duplicates | fixed (low) | zz_bughunt_r40A_test.go in internal/quality |
| EM-141 | services email.go longerNames | STATE | One employer under a short and a long legal name: a job at the short name was moved although the mail names the title kept at the long one | fixed (high) | zz_bughunt_r40B_test.go in services; model of 17,000 mails |
| SR-44 | sources secretcv.go | STATE | A posting in a town outside the built-in list lost its town at the second fetch: openings in two towns became one and the other was closed | fixed (high) | zz_bughunt_r40C_test.go in internal/collect (fake boards) |
| SR-45 | sources secretcv.go | BND | A line break inside a JSON-LD string made the whole detail page unreadable | fixed (medium) | zz_bughunt_r40C_test.go in internal/sources |
| SV-36 | services settings.go SaveProvider | STATE | Tasks went on asking for the old model after the model of their provider was edited | fixed (medium) | zz_bughunt_r40D_test.go in services |
| LM-23 | llm cli.go claudeError | ERR | Reached limits and an empty balance of Claude Code were passing errors: three tries for every job; a short throttle stopped the run | fixed (medium) | zz_bughunt_r40D_test.go in internal/llm |
| LM-24 | llm openai.go | ERR | An empty OpenAI balance (429) was handled as a rate limit | fixed (medium) | zz_bughunt_r40D_test.go in internal/llm; the code of the error is from memory |
| LM-25 | llm openai.go, anthropic.go | SEC | A key repeated in the error of a server was shown and stored | fixed (low) | zz_bughunt_r40D_test.go in internal/llm |
| LM-26 | llm anthropic.go, manager.go | CONTRACT | A refused answer was missing in the usage table although it is billed | fixed (low) | zz_bughunt_r40D_test.go in internal/llm |
| MT-61 | match engine.go keepPrefiltered | STATE | Jobs that keep their older score after a refused key were missing in the counts | fixed (low) | zz_bughunt_r40D_test.go in internal/match |
| FE-145 | InboxPage.tsx toggleIn | STATE | In a saved view with a city and "unknown", switching the city off and on loses "unknown": postings without a city are missing | open (low) | by reading, from FE-142 |
| PG-20 | programs estimate.go NextWindow | STATE | A stated window of the autumn of next year hides the estimate of this year; a stated closing date alone counts as open from January | open (low) | seen in a sweep, from PG-19 |
| AP-82 | apply validate.go languageLands | BND | "Japanese", "Romanian", "Serbian customers" are invented although the profile names the country | open (low) | reproduced, not fixed |
| EM-142 | services email.go matching | STATE | Mails that name no job of the list, or fit two, can still move a job | partially fixed (2026-12-24) | two fixes: (1) named>1 needs a word-for-word title for a clear winner, else ambiguous (the open filter no longer picks); (2) namesUnrelatedTitle: a meaningfully named title that neither fits nor shares a meaningful word with the target AND is in the same language means the application is not in the list (generic wordings like "full time" exempt). Model R40B 20 seeds: wrong 11->6, wrong-and-moved 7->5, none/wrong 8->3, one/right 296->295; regression locks in TestBughuntR40BModel. REMAINING root cause: companyTargets best-score collapses brand/legal spellings of one employer to a single candidate and named==1 returns early; a per-application score with a clear winner is still a separate round |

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
| Batch worker treats a per-item permanent error as fatal for the batch | 1 (match drain); pipeline handles items separately | llm.PermanentItem |
| Substring check against a folded quote without empty/word-boundary guard | 2 (pipeline evidence, salary); profile/importcv already pads | — |
| Load, slow model call, save the old snapshot | 3 (Regenerate, Generate, SetTemplate) | — |
| Byte offset of a case-folded copy used on the original string | 1 (cleanTitle); other prefix checks use ASCII needles | — |
| Forced regeneration served from the LLM cache | 3 (interview, plan, apply); match re-score is deterministic and keeps the cache | llm.Task.Fresh |
| Component defined inside a render function | 1 (FieldsEditor) | `rg '^\s+const [A-Z]\w+ = \('` in tsx |
| Panel with per-job state reused for the next job | 6 panels, now keyed by job id | — |
| \\b next to a keyword that starts or ends with punctuation | 1 (keywordRegexp); the other patterns are fixed word lists | — |
| Date without a time stored as midnight UTC and compared with now | 1 at the source (collect.Normalize), plus old rows in checkDeadline | — |
| "+" and "#" dropped by textnorm.Key where they tell names apart | 2 (CanonicalKey, skillKey) | — |
| One bad imported value makes Save reject everything | 4 (link, project link, GPA, period) plus email | — |
| Name folding drops + and # | 4 | use textnorm.SignedKey for titles and skills |
| A whole record saved from a stale form | 1 | write only the edited fields |
| SQLite LIKE on Turkish text | 1 | compare with vardiya_fold on both sides |
| Aggregate query without the job_merges filter | 6 | rg 'FROM jobs' and check for job_merges |
| Late async result applied after cancel or a new query | 4 | run/seq ref checked before every setState |
| Go nil slice sent as null behind a TypeScript cast | 1 | no casts on binding results; tsc then reports the null |
| Fix makes a failed item retry without a pause | 1 | back off in the runner |
| Test hidden by an installed or missing tool | 1 | run typst tests with and without pdftotext |
| Check that only a debounce has saved before an action reads the store | 3 | await the pending save |
| Test wraps an error by hand that production never wraps | 1 | use the real adapter with httptest; llm.FaultOf |
| Files staged under the name that means ready | 1 | unpack to .part, rename last |
| Narrow wording fix tested only in the direction of the report | 6 | each wording change needs both a positive and a negative table |
| Browser dialog functions that the webview does not implement | 6 | lib/confirm.tsx; no window.confirm, alert or prompt in frontend/src |
| Source slug used as the employer | 6 | store.employerExpr |
| Missing list read as an empty list | 5 | errNoList |
| Mounted screens that never look again when they are shown | 4 | active prop; reload on return |
| Company slug used as the employer (continued) | 4 | store.EmployerSlug (name) |
| A fix for one wording breaks its neighbours | 6 | positive and negative table per rule |
| A 200 answer of the wrong shape counted as an empty source | 6 | an empty result needs positive evidence: list, form, root element or usable items |
| Controls out of reach in the smallest window | 5 | layout audit of every screen and dialog at 960x600 |
| A failed or refused run replaces a better older result | 2 | write only when the new result is at least as good |
| Result of a long call stored without checking that its subject is still the same | 6 | re-read title, state, merge and enabled flag right before the write |
| Lists read jobs.deadline_at without the user's own deadline | 3 | COALESCE with job_tracking.deadline_at |
| Turkish string literals shown in the English UI | 9 | every text shown goes through i18n.L |
| A wording rule widened for one case catches its neighbours | 11 | every new phrase needs a table of sentences that must not match |
| Wording rules regress without a labelled corpus | 15 | TestResponseCorpus: 344 labelled mails run on every change |
| Replace, remove or open of a file another goroutine may hold (Windows) | 5 files | internal/fsx for files of the data folder; plain os only for temp folders and paths the user picked |
| Agent CLI started without an explicit list of allowed tools | 2 | every run* adapter names what is allowed |
| Secret looked up by a fixed id while its destination comes from the database | 2 | bind the secret to its host, or keep the machine's own address on import |
| Go default sharing on Windows: a replaced file is locked or missing for a moment | 1 more | internal/fsx, also for Lstat |
| A large alternation run over every job text | 6 rules | a cheap word check first, with a generated test that the check hides nothing |
| A value that is protected in one place and reachable under another name | 2 | reserve the name; refuse database objects that run by themselves |
| SQL names compared with their case | 3 | lower() on both sides in keepMachine |
| Content trusted because the collector cleaned it, although a backup can bring it in | 1 | clean on read, right before it is rendered |
| A size limit per part of an archive, none for the sum | 2 | Docx headers and footers, PDF pages |
| A decoder that stops at the first bad byte, its error ignored | 1 | decodeBody; base64 keeps what came before |
| Agent CLI started with its default tools | 5 (codex, copilot, qwen, gemini, opencode in round 20) | every adapter names what is left or switches all off; a new adapter needs the same test |
| Looking for "intern" inside a word | 3 (form answers, two label readers) | whole words, or take out international/internal first |
| A quote that is found proves the whole entry | 4 (school, employer, certificate, licence) | each field that is copied must itself be in the source |
| Duration taken with the monotonic clock over a possible sleep | 1 | compare times after Round(0), or times read from the database |
| "Last run" in the future counts as recent | 5 | a negative age is not recent |
| A check by "a word of three letters" drops names made of short words | 1 | fall back to the whole phrase |
| A soft word ("unfortunately") plus a topic word taken for a decision | 1 rule inverted | the sentence must say no by itself; testdata/responses_r27.txt |
| `(?i)` on text with Turkish "İ" or "I", which it does not fold | 1 (extract.go); the other patterns name both letters or are header words nobody capitalises | test the text also in Turkish lower case |
| A rule made narrower to stop false hits loses the plain cases it had | 5 in round 28 (mail, pay, fee rules) | compare old and new rule on a fresh corpus before a commit; testdata/responses_r28.txt |
| A list of alternatives in one requirement read as one value | 6 (match filters: languages, class years, degrees, countries) | internal/match/zz_bughunt_r28B_test.go |
| Letters taken for something else by their value instead of their position (phantom glyph of the PDF reader) | reader replaced | internal/pdftext/walk.go; compare with pdftotext on files of real makers |
| Count put into a fixed plural text (English) | 9 keys | keys with .one and .other and i18n.LN; the keys left cannot be 1 or are rare |

## Yield
| round | units | findings | confirmed | rejected | critical | approx cost |
|---|---|---|---|---|---|---|
| 0 (gate) | tüm repo | vet/tsc/test temiz | - | - | - | düşük |
| 1 (review+confirm) | services, pdftext, webfetch, store | 16 | 14 | 2 | 6 | 4 review + 4 confirm child |
| 2 (fix) | 4 paket | 14 fixed (13 PASS + 1 SKIP) + 1 bonus (SaveIMAP) | - | - | - | 4 fix child + root gate |
| 3 (mini-tur: cross-package notlar) | collect, update, apply, typst | 4 | 1 fixed (AP-1) | 3 (WF-3 mekanizma yanlış, WF-4 check-only+pinning, TY-1 unreachable) | - | 4 confirm+fix child; WF-5 açık soru çıktı |
| 4 (WF-5) | collect + main.go | 1 | 1 fixed | 0 | - | 1 confirm+fix child + root gate |
| Stop rule | Yield düştü. Broad hunting durduruldu; kalan hedefler (pipeline, interview, emailimport, main, model) ancak gerçek sinyalle (CI hatası, runtime error, kullanıcı raporu) ele alınacak. Açık bulgu kalmadı; residual riskler aşağıda. | | | | | |

### Second hunt (2026-12-21, from dbd3d7a)
| round | units | findings | confirmed | rejected | critical/high | approx cost |
|---|---|---|---|---|---|---|
| 1 | fix diff bf17a4f..dbd3d7a, pipeline, main.go, match drain | 12 | 10 fixed | 2 | 1 (MT-1) | root only |
| 2 | interview, emailimport, apply, typst, model | 19 | 18 fixed | 1 | 8 | 3 review children |
| 3 | frontend | 14 | 13 fixed | 1 | 3 | 2 review children |
| 4 | collect, sources, youthall, match, salary, autopilot | 13 | 13 fixed | 0 | 3 | 2 review children |
| 5 | backup, llm CLI, profile import, doctext, programs | 11 | 11 fixed | 0 | 2 | 1 review child |
| 6 | own fix diff, sources, programs, tracker, quality, insights, store, frontend | 32 | 31 fixed | 1 | 0 critical, 8 high | 4 reviewers |
| 7 | round 6 diff, autopilot, remind, services, sources and settings screens, onboarding | 30 | 30 | 0 | 5 high | 3 reviewers |
| 8 | round 7 diff, apply, profile, store, email, quality, salary, services, frontend | 29 | 29 | 0 | 0 critical, 4 high | 3 reviewers |
| 9 | round 8 diff, migrations, backup, end-to-end flows, llm, insights, interview, programs, sources, fuzzing (11 targets), -race | 27 | 27 | 0 | 0 critical, 6 high | 3 reviewers |
| 10 | round 9 diff, tracker, remind, collect, ATS adapters, youthall, cv import, less-read screens, charset, long fuzz runs | 30 | 30 | 0 | 0 critical, 4 high | 3 reviewers |
| 11 | round 10 diff, main.go, random store sequences, end-to-end journeys, llm, apply, profile, settings, wizard; full -race | 26 | 26 | 0 | 0 critical, 3 high | 2 reviewers + main |
| 12 | round 11 diff, random store/apply/profile/reminder models, fuzzing, real app in server mode | 31 | 31 | 0 | 0 critical, 2 high | 3 reviewers + main |
| 13 | round 12 diff, mutated source fixtures, moving clock, backup/upgrade model, match and autopilot state machines, layout audit | 28 | 28 | 0 | 0 critical, 2 high | 2 reviewers + main |
| 14 | round 13 diff, youthall, programmes, insights, keywords, services; real app: first-run wizard, learning plan, programme dates, provider errors | 21 | 21 | 0 | 0 critical, 4 high | 2 reviewers + main |
| 15 | round 14 diff, services running together, LLM adapters, apply and interview validators, CV import | 34 | 34 | 0 | 0 critical, 4 high | 3 reviewers + main |
| 16 | round 15 diff, a whole journey through the app in both languages, fuzz and property tests of the parsers | 30 | 30 | 0 | 0 critical, 4 high | 3 reviewers + main |
| 17 | round 16 diff, upgrade from every schema, backup, IMAP, declarative sources, profile page races; full -race | 30 | 30 | 0 | 0 critical, 5 high | 3 reviewers + main |
| 18 | round 17 diff, branch against main on about 2,900 hand-written texts, services end to end, tray and window | 35 | 35 | 0 | 0 critical, 8 high | 3 reviewers + main |

### Third hunt (2026-12-22, from 931a1bd)
| round | units | findings | confirmed | rejected | medium or higher | approx cost |
|---|---|---|---|---|---|---|
| 19 | red CI of main: Windows file access, chaos test, linux-core job | 4 | 3 | 1 | 3 medium | main only |
| 20 | round 18 diff (mails, pay, fees, titles, store), security of all input boundaries, Windows run of round 19 | 32 | 29 | 1 (2 more open or accepted) | 1 critical, 1 high, 21 medium | 3 reviewers + main |
| 21 (last, stopped on request) | round 20 diff (mails, pay, fees, security), performance at 20,000 jobs | 25 | 24 | 0 (1 accepted) | 0 high, 19 medium | 4 reviewers + main |

The third hunt was stopped by the owner after round 21, not by the stop rule: round 21 still found medium bugs. Not reviewed yet, a good start for a later hunt:
- the whole diff of round 21, above all the mail rules (response.go), the pay, fee and country rules, the word check of the fee rules, the job list query and its index, and the import checks of backup.go
- the two frontend fixes of round 21 were not clicked through; most frontend screens got no fresh review in this hunt
- the CV file parsers and MIME parsing got no fresh review in this hunt
- concurrency was only checked with -race and the chaos test; performance only on Linux with a warm cache
- mails: on 100 new mails the rules got 68 right, 19 decisions missed, 12 read as a receipt or the reverse, 1 wrong (before its fix); still missed are free-form rejections, informal invitations and offers. "Unfortunately" is the weakest rule
- open question for the owner: SEC-7

### Fourth hunt (2026-12-22, from eedd57d)
| round | units | findings | confirmed | rejected | medium or higher | approx cost |
|---|---|---|---|---|---|---|
| 22 | round 21 diff: mails, pay, fees, countries, search, import checks | 7 | 5 | 1 (1 more open, low) | 4 medium | main only |
| 23 | frontend: all screens read once, real app in server mode; round 21 frontend fixes | 5 | 4 | 1 | 1 high, 1 medium | 1 reviewer + main |
| 24 | CV parsers (DOCX, PDF, text), MIME parsing, quoted history, links in mails | 11 | 10 | 0 (1 open question) | 1 high, 3 medium | 1 reviewer + main |
| 25 | every LLM provider that runs as a process; codex, copilot, qwen, gemini and opencode with the real programs | 6 | 4 | 1 (1 open question) | 1 high, 2 medium | main only |
| 26 | diffs of rounds 22 to 25; import by URL, job boards, youthall, CV import, applications, interview, match, llm manager, autopilot; fuzzing of the mail, DOCX and PDF readers | 21 | 19 | 1 (1 more open, low) | 10 medium | 2 reviewers + main |

The fourth hunt ended after its five rounds, as asked, not by the stop rule: round 26 still found medium bugs. For a later hunt:
- not read: decl_load.go, profile_queries.go, the limiter and scheduler of collect; iskur.go and kariyerkapisi.go only in part
- SEC-7, SEC-16 and PR-1 were settled after round 26; open and low: WF-19 and one mail finding of round 22
- not checked: macOS, Windows, real accounts of the command-line providers, a real mailbox

### Fifth hunt (2026-12-23, from c1ed93b)
| round | units | findings | confirmed | rejected | medium or higher | approx cost |
|---|---|---|---|---|---|---|
| 27 | diffs of round 26 and PR 4; collect limiter and scheduler, declarative sources, iskur, kariyerkapisi, profile queries; mail, pay and fee rules on 235 mails, 115 pay and 42 fee texts; WF-19 | 26 | 25 (WF-19 included) | 1 | 2 high, 13 medium | 3 reviewers + main |
| 28 | round 27 diff (460 mails, 67 pay and 60 fee texts against main), import, extraction, match filters and engine, mail plumbing, store upsert and merge; today, applications, insights, tracker, saved and sources screens | 45 | 44 | 1 | 2 high (both from round 27), 19 medium | 4 reviewers + main |
| 29 | round 28 diff (231 mails, 175 filter strings, 60 pay and 48 fee texts against main and round 27), autopilot, llm, backup, remind, main.go; CV import, PDF and DOCX readers, apply, interview, programs; inbox, profile, settings, programs, wizard, palette | 37 | 36 | 0 (1 open, low) | 2 high (1 from round 28), 16 medium | 4 reviewers + main |
| 30 | round 29 diff (261 mails, 136 filter strings, 40 pay and 46 fee texts; about 40 PDFs), all source adapters, collect, youthall, programme list; store lists, insights, quality scan, tracker, update; whole journeys in the real app; PT-11 | 23 | 23 | 0 | 3 high (1 from rounds 28 and 29), 9 medium | 4 reviewers + main |
| 31 | round 30 diff (mail rules on 400 fresh mails, 100 of them blind: 0 wrong states; PDF walker with 25 new files and fuzzing), alert mails, import by link, upgrade from v0.9.2, macOS and Windows code read; 13 whole journeys in the real app with a fake provider and mailbox | 21 | 21 | 0 | 0 high, 10 medium | 4 reviewers + main |
| 32 | round 31 diff (109 response mails, 32 alerts, 147 PDFs, old against new); application answers, validator, roles, insights, interview, programmes; concurrency, restarts, broken database, 20,000 and 50,000 jobs; screens in Turkish in three time zones | 27 | 27 | 0 | 1 high, 13 medium | 4 reviewers + main |
| 33 | round 32 diff (530 titles, 600 mail texts, generated profiles, old against new); providers and CLI programs, backup, files, page fetch; all sources, collect, pay, market; profile editors, translations, plans, mail account, settings in the real app | 26 | 26 | 0 | 1 high (data loss by clearing a name), 11 medium | 4 reviewers + main |
| 34 | round 33 diff (4,600 pay lines, 2,600 mail lines, old against new); CV and letter from profile to rendered page; autopilot, reminders, notifications, matching, start of the app; five people of different professions from the wizard to an answer in the real app | 26 | 26 | 0 | 1 high, 13 medium | 4 reviewers + main |
| 35 | round 34 diff (5,000 profiles, 21,000 pay lines, old against new); the path of a posting through the model, scoring, cache; which job a mail belongs to, CV import, exports, quality rules; state handling of nearly all frontend files | 20 | 20 | 0 | 2 high, 7 medium | 4 reviewers + main |
| 36 | round 35 diff (56,000 place texts, old against new); property and model tests (filters, collect, profile, insights, reminders, autopilot, backup, score); upgrade from v0.9.2 and a year of use; 67 random walks through the real app (no bug of their own) | 16 | 16 | 0 | 0 high, 4 medium | 4 reviewers + main |
| 37 | round 36 diff (457,000 pay texts, 42,000 places, old against new); model of a mailbox and its applications; security of untrusted input and users outside Turkey; code never read completely (services, insights, build and release files, docs) | 18 | 18 | 0 | 3 high, 7 medium | 4 reviewers + main |
| 38 | round 37 diff (mailbox model with places and legal names); model of people and postings, 25 days of a job pool; model of CVs and packages; whole journeys in the real app, keyboard only | 31 | 30 | 0 | 4 high, 14 medium | 4 reviewers + main |
| 39 | round 38 diff (two reviewers, old against new); model of reading, fraud signals and duplicates; weeks of background work with a fake clock; screens not driven before | 24 | 23 | 0 | 0 high, 9 medium (PG-18 taken back) | 4 reviewers + main |
| 40 | round 39 diff; model of mails with natural weights; model of 17 job boards; model of providers and scoring (cut short, the hunt ended) | 16 | 12 | 0 | 2 high, 6 medium | 4 reviewers + main |

The fifth hunt ended after round 40 at the request of the owner, NOT by the stop condition (two full rounds in a row with fewer than three confirmed bugs each and none critical): the smallest rounds brought 12 and 16. 347 bugs were fixed in 14 rounds (23 high, 151 medium, none critical). Round 40 was cut short; its reviewers handed back what was confirmed by then. For a later hunt:
- Reviewed: the diff of round 39 (one reviewer; importcv, languages in letters, fetchOne, scheduler, watch runs and update check by reading only, its frontend part neither run nor type-checked by the reviewer). NOT reviewed by a second reviewer: the diff of round 40 (email.go longerNames, secretcv.go, llm, settings.go, quality, duplicates, seniority); it was read once by the main session, and the full gate passes.
- Most productive: model tests with a known truth (rounds 36 to 40, the `*Model*`, `*Pool*`, `*Weeks*` and `*Boards*` tests; more seeds with R38B_RUNS, R39C_RUNS, R40B_RUNS, R40C_RUNS). Fixes caused new bugs in every round, most in the matching of mails (services/email.go), the pay and mail wording rules and the fraud signals.
- Without a model: Youthall, Hacker News, internal/webfetch, the mail check with two mailboxes, digest, backups before an import, command line providers, embeddings.
- Not driven in the real app: the settings screens (add, test, edit and delete providers, routing, usage, match settings), the country field of the wizard by itself, "strengthen bullets".
- Read only in part or not at all: internal/apply lexicon.go, wails_tools.nsh, the AppImage build script.
- Suspected, not confirmed: SmartRecruiters may miss a posting when the list moves between two pages; two presses of "regenerate" at once may pay twice; a stop in the middle of a run paid twice for one answer in 3 of 150 runs; project.nsi removes the whole install folder.
- TestRenderAndExtract (internal/typst) fails when both typst and pdftotext are installed, also before this hunt; without typst it is skipped.
- Not checked: macOS and Windows beyond the builds of CI, a real mailbox, real providers and job sites.

### Sixth hunt (2026-12-27, from claude/fervent-mendel-6249zc; runs until the owner stops it)
| round | units | findings | confirmed | rejected | medium or higher | approx cost |
|---|---|---|---|---|---|---|
| 41 | code of the last session: matching and CV without a provider, Typst install, browser extension and receiver, proxy, split screens in the real app | 27 | 27 | 0 | 1 high, 15 medium | 4 reviewers + main |
| 42 | fixes of round 41, digest and mail, backup, web pages and robots.txt, CLI providers, embeddings, Hacker News | 19 | 19 | 0 | 1 high, 9 medium | 3 reviewers + main |
| 43 | fixes of round 42, settings with a provider, backup/time/queue, keyboard and small windows | 29 | 29 | 0 | 3 high, 13 medium | 4 reviewers + main |
| 44 | fixes of round 43, applications and grounding, sources and response mails | 24 | 24 | 0 | 3 high, 15 medium | 3 reviewers + main |
| 45 | fixes of round 44, pay texts and insights, UI with slow, failing and AI answers | 24 | 24 | 0 | 5 high, 12 medium | 3 reviewers + main |
| 46 | fixes of round 45, mail reading and CV import, UI with late answers | 25 | 25 | 0 | 0 high, 12 medium | 3 reviewers + main |
| 47 | fixes of round 46, data after a cut-off, feeds and matching | 22 | 22 | 0 | 1 high, 12 medium | 3 reviewers + main |
| 48 | fixes of round 47, extension and file reading, UI state and accessibility | 22 | 22 | 0 | 1 high, 11 medium | 3 reviewers + main |
| 49 | fixes of round 48, quality flags, insights, roles, interview numbers, feeds and LLM faults | 22 | 22 | 0 | 2 high, 14 medium | 3 reviewers + main |
| 50 | fixes of round 49, tracker, reminders and merging, first run, profile editor and sources | 26 | 26 | 0 | 3 high, 9 medium | 3 reviewers + main |
| 51 | fixes of round 50, HN and YAML sources, CV output, start on a locked disk, plans, exports | 25 | 25 | 0 | 2 high, 11 medium | 3 reviewers + main |
| 52 | fixes of round 51, inbox and search, applications and learning plans | 24 | 24 | 0 | 1 high, 14 medium | 3 reviewers + main |
| 53 | fixes of round 52, matching/providers/autopilot, programmes/sources/onboarding | 22 | 22 | 0 | 2 high, 14 medium | 3 reviewers + main |
| 54 | fixes of round 53, clip/extension/e-mail, tracker/reminders/backup | 23 | 23 | 0 | 2 high, 15 medium | 3 reviewers + main |
| 55 | fixes of round 54, insights/profile, sources and settings | 24 | 24 | 0 | 1 high, 12 medium | 3 reviewers + main |
| 56 | fixes of round 55, schedule/start/Youthall, inbox at scale, accessibility | 24 | 24 | 0 | 2 high, 12 medium | 3 reviewers + main |
| 57 | fixes of round 56, silent failures, dialogs/wizard/dark theme | 22 | 22 | 0 | 2 high, 12 medium | 3 reviewers + main |
| 58 | review of the round-57 diff; scoring and quality rules; CV, letter and PDF output | 24 | 24 | 0 | 0 (4 high, about 14 medium) | 3 reviewers |
| 59 | review of the round-58 diff; model handling, extension and learning plans; inbox at scale and duplicates | 24 | 24 | 0 | 0 (2 high, about 15 medium) | 3 reviewers |
| 60 | review of the first round-59 diff; autopilot, notices, backup, statistics | 14 | 14 | 0 | 0 (4 high, about 8 medium) | 2 reviewers |
| 61 | review of the diffs of rounds 59-60; settings, providers, profile editor, company card, salary scope | 19 | 19 | 0 | 0 (4 high, about 9 medium) | 2 reviewers |
| 62 | review of the round-61 diff; variants, CV import, translate, programmes, digest, autopilot settings, calendar | 16 | 16 | 0 | 0 | 2 reviewers |
| 63 | review of the round-62 diff; strengthen bullets, digest, reminders, merge undo, English UI, keyboard | 15 | 15 | 0 | 0 (2 high, about 9 medium) | 2 reviewers |
| 64 | review of the round-63 diff; restore of an old backup, documents, interview, tracker, exports, own sources, concurrency | 13 | 13 | 0 | 0 (7 medium) | 2 reviewers |
| 65 | review of the round-64 diff; UI journeys | 10 | 10 | 0 | 0 (6 medium) | 2 reviewers |
| 66 | review of the round-65 diff; UI areas only read before | 12 | 12 | 0 | 0 (1 high) | 2 reviewers |
| 67 | review of the round-66 diff; weeks of use | 11 | 12 | 0 | 0 (6 medium) | 2 reviewers |
| 68 | review of the round-67 diff; little covered areas | 14 | 14 | 0 | 0 (1 high, 7 medium) | 2 reviewers |
| 69 | review of the round-68 diff; failures, restore, time, exports | 15 | 15 | 0 | 0 (2 high, 8 medium) | 2 reviewers |
| 70 | review of the round-69 diff; little covered areas | 14 | 14 | 0 | 0 (2 high, 7 medium) | 2 reviewers, chaos test |
| 71 | review of the round-70 diff; variants, first start, restore | 11 | 11 | 0 | 0 (2 high, 6 medium) | 2 reviewers |
| 72 | review of the round-71 diff; mail, merges, extension pages, custom sources | 12 | 12 | 0 | 0 (2 high, 6 medium) | 2 reviewers |
| 73 | review of the round-72 diff; variants, queues, PDFs, calendar, keyboard | 13 | 13 | 0 | 0 (2 high, 10 medium) | 2 reviewers |
| 74 | review of the round-73 diff; autopilot in the UI, upgrades, hand-edited files, parsing | 15 | 15 | 0 | 0 (4 high, 7 medium, 4 low) | 2 reviewers |
| 75 | review of the round-74 diff; autopilot over changes, plans, interviews, board, extension | 12 | 12 | 0 | 0 (9 medium, 3 low) | 2 reviewers |
| 76 | review of the round-75 diff; app killed, second start, first run, provider changes, extension | 11 | 11 | 0 | 0 (3 high, 6 medium, 2 low) | 2 reviewers |
| 77 | review of the round-76 diff; kills, refused providers, merge and undo, long lists, packages | 10 | 10 | 0 | 0 (2 high, 3 medium, 5 low) | 2 reviewers |
| 78 | review of the round-77 diff; IMAP, sources, saved views, tracker dates | 11 | 10 | 1 | 0 (1 medium-high, 3 medium, 6 low) | 2 reviewers |
| 79 | review of the round-78 diff; sources not read any more, saved views, provider replaced, reminders, keyboard | 10 | 9 | 0 (1 decision) | 0 (1 medium-high, 4 medium, 4 low) | 2 reviewers |
| 80 | review of the round-79 diff; adding companies, provider changed in a run, company notes, PDF, wizard | 12 | 12 | 0 | 0 (1 high, 1 medium-high, 4 medium, 6 low) | 2 reviewers |
| 81 | review of the round-80 diff; page intake, packages during provider changes, backup, CV PDF, profile IDs, autopilot card | 10 | 10 | 0 | 0 (1 medium-high, 3 medium, 2 medium-low, 1 low-medium, 3 low) | 2 reviewers |
| 82 | review of the round-81 diff; quick changes in the browser (tracker, settings, sources), package, profile, extension over HTTP, autopilot at midnight | 13 | 13 | 0 | 0 (1 medium-high, 7 medium, 1 low-medium, 4 low) | 2 reviewers |
| 83 | review of the round-82 diff; backup under load, inbox fields, package of a merged job, CV import and variants, reminders | 11 | 11 | 0 | 0 (4 medium, 2 low-medium, 5 low) | 2 reviewers |
| 84 | review of the round-83 diff; restore, inbox extraction, switches, salary texts, profile dialogs | 13 | 13 | 0 | 0 (2 high, 4 medium, 7 low) | 2 reviewers |
| 85 | review of the round-84 diff; restore during a fetch, merges, YAML files, CV contact line | 9 | 9 | 0 | 0 (3 high, 4 medium, 1 medium-low, 1 low) | 2 reviewers |
| 86 | review of the round-85 diff; CV import, setup wizard, extension link, text exports | 12 | 12 | 0 | 0 (6 medium, 4 low-medium, 2 low) | 2 reviewers |
| 87 | review of the round-86 diff; autopilot with failing providers, CV import in other languages, adding boards, tracker | 14 | 14 | 0 | 1 high, 4 medium, 6 low-medium, 3 low | 2 reviewers |
| 88 | review of the round-87 diff; autopilot with the real pipeline, PDF forms, forwarded and English mails, saved views, extension, backup | 11 | 11 | 0 | 5 medium, 4 medium-low, 1 low-medium, 1 low | 2 reviewers |
| 89 | review of the round-88 diff; feeds after a gap, number fields, merges in the statistics, backup, packages | 12 | 12 | 0 | 3 high (all from round 88), 5 medium, 4 low | 2 reviewers |
| 90 | review of the round-89 diff; restore, CV files, packages, settings, programs, watched companies, keyboard | 10 | 10 | 0 | 2 high, 2 medium (all four from round 89), 6 low | 2 reviewers |
| 91 | review of the round-90 diff; CV import and packages in the UI, first run, tracker, mailbox, pages added by hand, filters, pay, 20,000 jobs | 12 | 12 | 0 | 2 high and 3 medium from round 90, 4 medium, 3 low | 2 reviewers |
| 92 | review of the round-91 diff; first-jobs step with a provider, IMAP servers, extension in Chromium | 13 | 13 | 0 | 2 high, 4 medium and 2 low from A (5 regressions), 2 medium, 1 medium-low, 2 low from B | 2 reviewers |
| 93 | review of the round-92 diff; fetch while a job or package is open, tracker, numbers, sources, restore, mail to state, settings, wizard in Turkish | 12 | 12 | 0 | 2 high, 4 medium, 3 low from A (6 regressions), 1 medium, 2 low from B | 2 reviewers |
| 94 | review of the round-93 diff; autopilot, restore, old databases, CV files, packages to PDF, 5,000 jobs, wizard, layout, keyboard | 10 | 10 | 0 | 3 high, 3 medium from A (3 regressions), 1 medium, 3 low from B | 2 reviewers |
| 95 | review of the round-94 diff; second CV over an edited profile, profile screen, inbox filters and views, interview preparation, providers, adding by link | 14 | 14 | 0 | 3 high, 4 medium from A (all regressions), 3 medium, 4 low from B | 2 reviewers |
| 96 | review of the round-95 diff; merged copies, hand-set fields, mail files, two windows, autopilot with failing providers, learning plans, views, keyboard | 14 | 14 | 0 | 3 high, 4 medium from A (regressions), 3 medium, 4 low from B | 2 reviewers; last round, stopped by the user |

Round 41, fixed (tests: `zz_bughunt_r41_test.go` in match, apply, typst, pipeline, webfetch, clip; `match/skills_test.go`; `e2e/regressions.spec.ts`, `e2e/extension.spec.ts`):
- MF-1 everyday words counted as skills ("excellent" = Excel, "sales" = Salesforce). Class: `stem` is a prefilter tool, never proof that a text names something. `match/skills.go` compares words up to their endings; names that are also words use the shared rules, now in `grounding/names.go`.
- MF-2 licence of another class counted; MF-3 ".NET" missed in "ASP.NET"; MF-4 "Mühendisi" is not "Engineer"; MF-5 banner "profile changed" without a provider never went away; MF-6 postings without text left "Bugün" after an estimate run.
- LA-1 (high) CV without a provider left out certifications and projects without bullets; LA-2 answers could not be rebuilt from the profile; LA-3 a broken typst on PATH hid the installed copy; LA-4 the user's own letter was flagged.
- EX-1 wrong JSON-LD block taken (page of a single-page app); EX-2 postings behind "#/..." overwrote each other; EX-3 ASP.NET pages refused; EX-4 a posting already collected from a board was added twice (also "add by URL"); EX-5 text typed into rich-text fields was sent; EX-6 closing the popup cancelled the storing; EX-7 old address sent after a route change; EX-8 a hidden previous view was read; EX-9 switching on and off at once.
- PX-1 the proxy's address in full-width letters was dialed; PX-2 one temporary DNS error switched the check of a host off.
- UI-1 a wrong typst path gave no reason; UI-2 no install button on an existing package; UI-3 letter button without a provider ended in a routing error; UI-4 the approximate score vanished in the detail of a never matched job (the list row still shows none, accepted); UI-5 deadline cut off on "Bugün"; UI-6 pasted CV text lost on Back.
- Closed: "SmartRecruiters may miss a posting when the list moves between two pages": the pages are read first and a shrunk list is an error. Left (low): a list that moves and keeps its length.

Round 42, fixed (tests: `zz_bughunt_r42*_test.go` in match, pipeline, webfetch, sources, llm, apply, backup, autopilot; `match/skills_table_test.go`):
- RV-1 (high, from EX-4) a page the user sent was thrown away when the job was known from an alert mail without text; RV-2 the page's own JSON-LD block refused over "(m/f/d)" or a canonical address; RV-3 a closed board job, or a board job instead of the user's own, was opened; RV-4 the lookup stopped at 500 postings and took `#utm_…` for a route.
- RV-5..8 (from MF-1..2) skills missed in lists, other word order, other language, lower case; "Yazılı" = "Yazılım"; licences written another way. Class: rules on how a skill may be written are measured, not argued: 322 rows, false 37 -> 4, missed 53 -> 37 (round 41 alone: 5 and 106); the test holds both counts.
- RV-9 the user's own answers were dropped when the posting no longer asks for them.
- DG/BK (3) the digest counted what the tracker does not and let a title write Markdown; an automatic backup of a damaged database pushed good ones out.
- NET-1 robots.txt rules with non-ASCII letters never matched; NET-2 a cancelled CLI provider left its child running; NET-3 empty embeddings were stored; NET-4 embeddings by position, not index; NET-5 a good answer lost over a left-over child; NET-6 "Join us" as a place; NET-7 identifier array.
- No finding: mail model with switched mailboxes, 5000 generated JSON-LD pages, fuzzing of the page and answer parsers. `taskkill` on Windows only compiled, not run.

Round 43, fixed (tests: `zz_bughunt_r43*_test.go` in match, pipeline, store, autopilot, backup, services; `e2e/settings.spec.ts`, `e2e/keyboard.spec.ts`):
- RV-10 (high) postings behind "#job=1" / "#jobs/1" overwrote each other again; RV-11 (high) filling a mail job from a page replaced employer and place by the site's name; RV-12 the block of another posting taken when titles contain each other; RV-13 the text went into a merged-away copy; RV-14 a mail job not known under the address the browser shows (now by the site's own number).
- RV-15 everyday phrases as skills ("next step" = Next.js, "management team" = Team management); RV-16 a driving licence read into "medeni hakları kullanma ehliyeti" and "driver's route"; RV-17 `LocalFit` 8 times slower (English forms are now made once per word; `BenchmarkLocalFit`).
- UI-7 (high) "s"/Save turned an application into "saved", hide + show turned it into "new"; showing again takes the hiding back (`Store.Unhide`). UI-8 arrow keys in an open menu moved the inbox below (one shared `Menu`). UI-9 choosing a state with the arrow keys stored every state passed (`SettledSelect`, also in the field editor). UI-10 an offer or rejection taken back stayed in the week and the digest. UI-11 controls outside a 960 px window; UI-12 shortcuts dead after a click on a checkbox; UI-13 focus lost when the tracker panel closes; UI-14 contrast of the selected row.
- DS-1 taking back a wrong answer moved the application date (reminders, mail matching); DS-2 closing the app used up the retries of a reading; DS-3 autopilot switched on with the clock ahead; DS-4 a leftover score request of an old profile swallowed the new one; DS-5 a variant made after a failed restore blocked it for good.
- SE-1 texts asked to connect a provider that is connected; SE-2 questions asked for in Turkish in the English UI; SE-3 "Strengthen bullets" without a provider ended after the answers were typed; SE-4 a task route could not be set back to none; SE-5 internal provider ids shown; SE-6 preset names in the language of the day they were added; SE-7 raw library error for a wrong address; SE-8 a deleted embedding provider was saved again.
- The UI tests build with the tag `e2e`: keys in memory, as there is no keychain on the test machines. No release build sets it.
- No finding: backup round trips with random data (30 tables), interrupted restore, `-race` over run/cancel/resume.

Round 44, fixed (tests: `zz_bughunt_r44*_test.go` in pipeline, autopilot, store, collect, emailimport, apply, interview; `e2e/keyboard.spec.ts`):
- RV-18 a login wall or a wrapped address renamed the job of an alert mail (gap of RV-14); RV-19 a computer clock that is behind for a moment moved the start of the autopilot back and old jobs were paid for (gap of DS-3); RV-20 undoing "hidden" in the state list was a new application (now in `setStateTx`, for every caller); RV-21 the block of the job before with the shorter title was taken (gap of RV-12); RV-22 an offer taken back was a new interview of the week (`StandingAnswer`, `StandingResponse`); RV-23 a choice taken back while the first was being stored was dropped; RV-24 Enter on a filter opened the posting; RV-25 focus lost after a state change in the tracker panel. "#/ilan/2?utm_source=x" was a second job.
- EM-90 (high) "we will send you an offer once ..." set the state "offer" (`offerToCome`).
- CO-50 (high) "Junior Product Manager" was a manager; CO-51 (high) departments and the boss's title gave the level ("Genel Müdürlük Güvenlik Görevlisi", "Direktör Asistanı"); CO-52 postings of a feed without employers merged; CO-53 "Stajını Tamamlamış" and "Staj Koordinatörü" were internships; CO-54 "Full Time / Part Time" was part-time only; CO-55 "London or Istanbul" left out by the country filter. Stored rows: migration 1244.
- ST-60 searching "Ar-Ge" or "e-ticaret" matched unrelated postings.
- AP-90 (missed inventions) Turkish number words with endings or written together; AP-91 "doubled", "hundreds of" without any source; AP-92 "May 2023" flagged as a name, "Ocak" (stove) as January; AP-93 own lengths in months flagged, interview preparation refused; AP-94 own class year flagged; AP-95 "TL"/"TRY", "Almanya"/"Germany" flagged; AP-96 "10 000", "1,250,000.00", "2 buçuk milyon" misread; AP-97 notice period in the wrong language in form answers (a test of round 32 had expected it).
- Reported but not true as such: "Istanbul Street, Berlin, Germany" passes a TR filter. It does, but through the first place name found (old, rare); the test of the report used a source without an adapter and proved nothing.
- No finding: 100 response mails besides EM-90, 85 role titles, 1,500 profile round trips, Typst special characters.
- Open, low: a tab inside a bullet printed without a space; "Savannah, Georgia, USA" gets the country GE.

Round 45, fixed (tests: `zz_bughunt_r45*_test.go` in salary, webfetch, insights, pipeline, emailimport, collect, apply; `e2e/answers.spec.ts` with a fake provider in `e2e/provider.ts`):
- SA-45 "35-40.000 TL" shares the thousands; "Band 6 - £37,338" is no range; "€400" is an allowance per month; "asgari ücret + 5.000 TL" is the sum; "nöbet başı" is pay per piece; net is kept beside a gross amount. Migration 1245 reads the pay again.
- WF-45 only the first address of a site was dialed; IN-45 insights did not know "Kadıköy / İstanbul"; week buckets in local time; closing reminder across a clock change; JSON-LD "Full-time".
- Regressions of round 44: a page sent for a mail job was dropped under another title; migration 1244 cleared right levels (now `collect.ReadTitlesAgainOnce`, by the classifier itself); "Stajını Yapacak", "Accounting, Co-op"; months in Turkish lists; "in half", "twice as many"; "euro" supported "European"; "on iki buçuk" was 2.5; "teklif aşaması" hid an invitation.
- FE-45 Enter in list fields; text typed in a section while it is rewritten; unticked import changes and edited bullet wordings kept; an emptied CV bullet shows the text the CV uses; running interview feedback survives closing; no progress of an earlier run; names for fields without a label.
- Pattern: a fix by a wider pattern (LIKE, prefix, containment) needs control rows from the old behaviour, not only the reported case.
- Not covered: provider errors in the Turkish UI, a systematic run with slow backend calls.

Round 46, fixed (tests: `zz_bughunt_r46*_test.go` in apply, emailimport, pipeline, salary, collect, sources, profile, store; `e2e/slow.spec.ts`):
- Rules of round 45 that were too wide: "doubled" from any two numbers with that ratio, own class year with a field between, nationality words, offer mails, login pages taken for the posting, minimum wage plus a cap or a piece rate, co-op shops, "on two and a half".
- Mail: one FETCH for up to 100 mails started over at every check on a slow line (now batches, what was read counts); base64 with inner padding or a footer; a header line without a colon.
- İŞKUR form words as a city (format assumed, not seen in a capture); an old deadline left in the Kariyer Kapısı text; imported jobs out of order; a skill group found by its translated name; migration 1233 deleted "Competitive - DOE".
- UI, class "an answer asked for before a change is applied after it": inbox list, Bugün, tracker, programs, learning plans, YAML check. Every reload next to an optimistic change needs `useLatestRequest` and an `invalidate` at the change.
- A double click on a row that leaves hit the next row; a refused API key was retried for minutes without a word; English library errors (LLM answer, YAML) in the Turkish UI; profile warnings kept the old language.
- Found by the full run: "4. sınıf öğrencisisin" in interview outlines, broken by the narrower class rule.
- Open, low: an employer named after a month ("Nisan Eczanesi") gives a warning; provider HTTP errors (429, 502 pages) are shown as the provider wrote them.

Round 47, fixed (tests: `zz_bughunt_r47*_test.go` in emailimport, salary, pipeline, apply, profile, backup, services, autopilot, programs, collect, match, sources):
- Rules of round 46: "happy to offer you an interview ... offer letter" became an offer (high); an offer "being extended/made" was missed; the low end of "Salary band 45.000 - 55.000" was dropped; "asgari ücret + 5.000 net"; a title head of short words matched a login page; "Polished floors" supported Poland; "100 aktif kullanıcıdan 200" is a doubling; "3. sınıfta okuduğum için"; imports into a profile kept from old to new; base64 on one line.
- Cut-off and unwritable data: a backup in the applications folder packed itself without end; linked variants left out of the backup, a linked profile replaced by a save; a job "queued" with nothing in the queue; a notice shown each minute while the database is locked (`Store.MarkNotified` remembers it); scores finished by Resume needed a new budget; an opening announced again in another time zone.
- Feeds: jobs of a feed keep their row when the employer's own board is added (`RenameEmployerKeys`; rows that were split before stay split); about 90 more countries; "Hybrid Cloud Engineer" is no work mode; a second Greenhouse type field; Recruitee pay (values assumed, the capture has nulls); `levelRank` compiled its patterns per call; Arbeitnow follows `links.next` instead of guessing the page size.
- Open, low: `writeAtomic` does not fsync; Ashby `secondaryLocations[].address` is not used (no capture with values).

Round 48, fixed (tests: `zz_bughunt_r48*_test.go`, `frontend/e2e/round48.spec.ts`, two in `frontend/e2e/extension.spec.ts`):
- Rules of round 47: `RenameEmployerKeys` gave jobs that a board lists to a second board of the same employer (high); "offer you the opportunity to join" was no offer; a job scored by hand skipped the hard filters of the autopilot; city states as wanted cities; "Lebanon, New Hampshire, United States"; the English number "ten"; "Polish" after a sign; an allowance in brackets, a pay grade of three digits; CV sections sorted by a comparator that was no order.
- Reading: header and footer inside `main`/`article` belong to the posting; class years of Youthall programmes; a CV with a password said "malformed" (now `pdftext.ErrProtected`); extension: a Greenhouse frame, a token that is no token; a window cut to a smaller screen hung over its edge.
- UI: an open "regenerate" question started a second rewrite and unlocked the first (typed letter lost); CV preview cut off at 960 px; mailbox settings lost on a tab change; ticked values below "show all"; day cut by the months passed (both date controls, `useWantedDay`); names for selects; "Posting" reachable by keyboard; "Saved" after a further edit.

Round 49, fixed (tests: `zz_bughunt_r49*_test.go`, `frontend/e2e/popup.spec.ts`):
- Rules of round 48: "the opportunity to join our team for an interview / a trial shift" became an offer (high); "Band 5 - £15.50 per hour" read as 5-15.50 and "Salary band: 120-150k" as 150k (high); jobs found on Youthall came back as new ones when the employer's board was added; "Turkey, Romania, United States" was the US; site menu and footer inside `<main>` taken for the posting; "(yemek hariç)"; "• Polish glassware" supported Poland; the extension measured menu and footer as posting text.
- Quality: a posting with a deadline to come was closed after 60 days (`quality.StillOpen`, deadlines more than 180 days off do not count); a copy without a city joined the openings of two cities; "İstanbul Üniversitesi" and "İstanbul Teknik Üniversitesi" were one employer; amounts in lures ("2.000 TL", "£300"); honest lines ("get rich experience", "network marketing değildir", reimbursed register fees).
- Insights, roles, interview: "Basic/Advanced Life Support" were one skill; a motorcycle licence proved class B; social security, food scientist, plant fitter and others were technology; ordinal words support their number.
- Feeds and LLM: RemoteOK text encoded twice; Himalayas `expiryDate`; Lever `null` closed a board; a source with `countries` dropped postings that name no place (now kept, "Asia" is still dropped); Turkish country names; HTTP 404 of a provider is a refusal, not an outage; a draft inside unfinished `<think>` was the answer.
- Open, low: "Koç" / "Koç Üniversitesi" are one employer; duplicates are not searched among more than 400 postings with one first word; "USA, Canada, USA timezones" gets CA.

Round 50, fixed (tests: `zz_bughunt_r50*_test.go`, `frontend/e2e/round50.spec.ts`, one in `frontend/e2e/extension.spec.ts`):
- Rules of round 49: ordinals supported any count (now only a school class), hourly bands lost their low end, offers that name the hours, the subject of a job over the job in roles, "and/ve/und" in company names, licence classes, pages that are mostly links.
- Merging: a saved copy merged into a hidden job was lost; a deadline typed into the copy's fields was lost; undoing a merge kept the moved star (`job_merges.star_from`).
- Deadlines: the user's own date left at 00:00 moved to another day in another time zone (now `model.EndOfDay`, `model.DeadlineEnd` for old rows); insights and the hard filter took it as past from midnight; matching ignored the user's own deadline.
- Bugün: jobs that closed while the app was off were not named (`jobs.closed_at`, set by `closeJob`; no trigger, as backups with triggers are refused); the tray counted kinds of reminders that are switched off.
- Profile and wizard: a section opened scrolled; why Save is off was out of sight; "Back" lost the CV reading that was paid for; focus lost after a move or a deletion; a repaired profile.yaml was not read again; Go texts in the old language.
- Sources: typed keywords lost on Escape; a late answer closed the reopened "add company" dialog and a test counted for another board; an older list undid a switch.
- Pattern: `useEffect(() => el.scrollTo())` returns a promise in new browsers, which React calls as a cleanup: write `void`.
- Open, low: text typed in the profile while a save is running is replaced by the answer (needs 0.5 s or more of delay).

Round 96, fixed (tests: `zz_bughunt_r96a/b/c_test.go`, `round96b.spec.ts`):
- R96A-1 only a sentence that gives the reader something outweighs a weak refusal, not a mention ("could only offer the position to one", "we may invite you", "all offers have been sent"; `reNoInvitation`). R96A-2 "your previous application ... you were unsuccessful" is the earlier one unless "on this occasion" follows; the part behind "but" of a weak refusal is read. R96A-3 the words straight after "your interview" say whether a booking or an upload failed (`notTheInterview`). R96A-5 more common refusals.
- R96A-4 a postcode or "40h" beside a town is dropped, not the town.
- R96A-6 names do not count for the language of the bullets. R96A-7 a retitled job of the profile stands for one job of the CV.
- R96B-1 a copy shows its state, and hiding one that is an application asks. R96B-2 a change of provider, key, model or route ends the autopilot's pause (`Revision`; `ClearRoute` raises it). R96B-3 the card says that no provider is chosen for scoring.
- R96B-4 saving a form of a profile that is no longer the active one asks and saves into that profile. R96B-5 mail import names jobs by title. R96B-6 focus kept in learning plans and in merge/unmerge. R96B-7 dialog header grows with a long title.
- OPEN, low: "i" with a combining dot (NFD "İ" lower-cased) shifts the capital check; short bullets that differ in one word start unticked; "your application upload for the ... role was unsuccessful" and a Turkish mail with an earlier refusal beside an invitation read as refusals; the card gives the general text for "model does not exist" and "insufficient balance".
- Not tested: a merge or removal while the package or interview dialog is open on screen, reply mails over a real IMAP server, the wizard's second run, macOS, Windows, Firefox, a real keychain.

Round 95, fixed (tests: `zz_bughunt_r95a/b/c_test.go`, `round95b.spec.ts`):
- R95A-1, -2, -4, -5 "unsuccessful" said of something near the application ("it", "your interview", "you applied and were") is now weak evidence (`refusedWeak`): it counts only when the mail neither invites, offers, asks to try again nor names a new job (`invites`, `reNewChance`). Nouns of other things (booking, upload) count only directly at the verb, not in a job title (`reForJob`); "I am emailing to let you know" is no call in vain (`reWritingNow`). More words for receipts with general terms.
- R95A-3 (from R94B-1) `grounding.Capitalised` finds the place behind "ß" by folding rune by rune.
- R95A-6, -7 contract, hours, time-zone words, codes and percentages are no town; `TownOrRemote` keeps its answers by text.
- Migration 1370: index for the keys; of two rows with "ß" the saved one takes the key first.
- R95B-1 a job retitled by hand is known by employer and months (`retitled`). R95B-2 a reworded bullet starts unticked with the profile's wording beside it (`nearBullets`), and so do bullets in another language than the profile's of that job. R95B-4 one phone number in several spellings, one driving licence under several names.
- R95B-3 DECISION: a change that replaces a value of the user starts unticked, in the profile's import and in the wizard.
- R95B-5 a job added by link leaves the saved view, like every other jump. R95B-6 a link already in the pool does not say "added". R95B-7 long section names of the profile menu wrap.
- OPEN, low: "SAP (FI, CO)" is split when its list field is edited; a page saying "This position is closed" is added as open.

Round 94, fixed (tests: `zz_bughunt_r94a/b/c_test.go`, `TestR94TurkishAnswerWords`, more rows in `TestR92UnsuccessfulInCommonWords`, `round94a.spec.ts`, `round94b.spec.ts`):
- R94A-1, -2, -3 (from R93A-1, -3) "it was unsuccessful" is the application only without a call or an upload before it (`reInVain`) and not behind an invitation; "recent/job/online application", "you interviewed well but were not"; a failed booking or check-in for an interview is no refusal.
- R94A-4 receipts with general terms ("dönüş yapılmazsa ... olumsuz sonuçlanmış demektir", "if you have not been invited within four weeks") decide nothing (`reWhenSoTR`, `reWhenSo`).
- R94A-5, -6 one rule for "town / Remote", `contract.TownOrRemote`, used by the hard filters and the place filter of the inbox (`vardiya_townorremote`); a town need not be in the app's list.
- R94B-1 "ß" folds to "ss"; migration 1370 moves the search index, job keys, notes, watchlist and saved views.
- R94B-2 autopilot without a profile says so; a manual run that has only a note is logged. R94B-3 the wizard's last button asks before a read CV is dropped. R94B-4 Today claims nothing about a missing profile.
- OPEN, low: "groesse" does not find "Größe"; a damaged profile.yaml logs a failed autopilot run at every tick with work.

Round 93, fixed (tests: `zz_bughunt_r93a/b_test.go`, more rows in `TestR92UnsuccessfulInCommonWords`, `round93a.spec.ts`, `round93b.spec.ts`):
- R93A-1, R93A-3 "you've been", "has on this occasion been", "weren't successful", "it was unsuccessful" behind a sentence about the application. "not successful" is judged by `unsuccessful()` too.
- R93A-2 (from R92A-6) "Kassel / Remote" for a wanted place that is not in the app's list. DECISION: "Germany / Remote" for who wants the whole country stays a remote job.
- R93A-4 (from R92B-4) a role added during any fetch of the wizard, or while it queues behind another run, is searched for (`askedAgain`, `errStartOver`); no second paid run.
- R93A-5 (from R92A-4) a greeting, a closing or a passive ("kapanmıştır") makes an answer a letter (`reLetter`).
- R93A-6 removing a mailbox asks first; a refusing keychain changes nothing.
- R93A-7 (from R92A-8) "M&S A.Ş." keeps its S (`reSAS` reads the raw name). A grade pasted with its scale over the old one is taken.
- R93B-1, R93B-2 at the end of a fetch the open job and the open package are read again: new title, "Closed", the note about a rewritten posting.
- R93B-3 an interview after one that was taken back counts in the week (`StandingAnswer`).
- OPEN, low: "48 T EUR" is read as an hourly wage; a single Turkish heading such as "Dil Becerileri" or "Mesleki Eğitim" is not known; an open package says nothing about a closed posting; theme choices are stored without a queue.

Round 92, fixed (tests: `zz_bughunt_r92a/b/c_test.go`, `round92a.spec.ts`, `round92b.spec.ts`):
- R92A-1, R92A-2 (from R91A-1) "unsuccessful" is judged at every place it stands, by its subject (`unsuccessful()`): the reader, the application, or a call or an upload in vain. Conditions count only in the same clause; "in the last round" is a stage of this process. Common wordings are in `TestR92UnsuccessfulInCommonWords`: extend that table before touching the rule.
- R92A-3 (from round 91) decimal field: a refused "-" or "/" leaves the number as it stands; typing anew after one works.
- R92A-4 (from R91A-3) a user's note above a forwarded mail is not its news (`reLetter`).
- R92A-5 Turkish CV headings are read in parts with their endings (`reTurkishSection`, `reHeadEnd`).
- R92A-6 "Istanbul / Remote" counts as that city for a wanted country or region too (`remoteOrThere`).
- R92A-7 "50 Tsd. - 60 Tsd. €" is read when euros are named. R92A-8 "Acme S.A.S.", "X Corp." and "N A.Ş." lose their legal form.
- R92B-1 a profile changed while the first jobs are scored starts the run over; coming back without a change does not pay again (profile version).
- R92B-2 a key refused during that run is told, with "Try again"; no "ready" when nothing was scored.
- R92B-3 a saved mailbox can be removed (`RemoveIMAP`): settings, password, position, waiting mails.
- R92B-4 roles changed during the wizard's own fetch are searched for. R92B-5 a mail server that is down is no wrong password.
- OPEN, low: "Deutsch von Vorteil", "German not a must", "interest in learning German" still exclude; "Geçen yılki başvurunuz olumsuz sonuçlanmıştı ancak ... davet ediyoruz" reads as a refusal; "17.500-20k net maaş" is not read as lira; after "Stop" while collecting the row still says "Done.".

Round 91, fixed (tests: `zz_bughunt_r91a_test.go`, `zz_bughunt_r91b_test.go`, `round91a.spec.ts`):
- R91A-1 (from R90A-1, R90A-2) "unsuccessful": an earlier refusal ("last time", "in 2024"), general terms ("if you hear nothing") and a failed call or upload named before "your application" are no news; job titles with "as a" no longer hide a refusal. One place decides now (`reUnsuccessful` in `verdict`).
- R91A-2 (from R90B-1) letters can be the name: "M&S", "M&Co" and "Plan A" keep their keys (`CompanyName`). LIMIT: a database already moved by migration 1360 of round 90 keeps notes joined for two such names.
- R91A-3 (from R90A-3) a short answer under "FW:" with news of its own is not replaced by the mail it quotes (`tells`).
- R91A-4 (from R90A-4) a CV is Turkish by one plain heading or by two kinds of section, not by "Eğitim Koleji" alone.
- R91A-5 (from R90B-2) an address inside a longer one is not "shown already" (`shows`); one DOCX link stored as two gets its address once; a deleted link gets none.
- R91A-6 (from R90A-6) digits typed behind a refused "/" or "-" do not join the number.
- R91A-7 (from R90B-4) giving the focus back does not scroll the page.
- R91B-1 with remote work off, "İstanbul / Remote" fits who wants İstanbul (`cityBesideRemote`); "İstanbul (Uzaktan)" is a remote job and does not, nor a job the user set to remote.
- R91B-2 a collected posting is known under the other addresses of its board: form, frame, old host (`boardPosting`).
- R91B-3 "120-150k" without a currency is no lira.
- R91B-4 "45-55 T€", "50 Tsd. Euro" are thousands, not an hourly wage.
- R91B-5 "willingness to learn German", "not essential" exclude nobody (`langNice`).
- Run without a finding: CV import with cut-off answers and unticked entries, two packages with unsaved text, the first run in both languages without a provider, one job through all stages, the same mail twice and a mailbox lost halfway, 16 page shapes, 115 pay texts, 20,000 jobs over a year.
- Not tested: a job closed or merged by a fetch while its package is made, the wizard with a provider through to scored jobs, several interviews and dates in the UI, the extension in a real browser, a real IMAP exchange, restore during a fetch, macOS and Windows.

Round 90, fixed (tests: `zz_bughunt_r90a_test.go`, `zz_bughunt_r90b_test.go`, `round90a.spec.ts`, `round90b.spec.ts`):
- R90A-1 (from R89A-1) "you were unsuccessful" is a refusal wherever it stands, except after "unless", "why", "in the event" and "unsuccessful in confirming/reaching ...".
- R90A-2 (from R89A-1) the subject right before "was unsuccessful" decides, not a "but", "our" or "call" somewhere after "your application".
- R90A-3 (from R89A-2) quotes of a forwarded mail are opened by depth (`outerQuotes`): two side by side, or a head in a language that is not known.
- R90A-4 (from R89A-3) Turkish headings with more on their line, or numbered (`reTurkishHead`, `reTurkishPlace`).
- R90A-5 whole-number fields take a comma too and show the rounded number on leaving the field ("1,25" was 15 on the way).
- R90A-6 (from R89B-2) the comma stays as typed, so the cursor does too; ",5" is 0.5; of "3,42 / 4" the first number is taken.
- R90B-1 the key of an employer has no legal form: "Acme A.Ş." is "Acme" for the watchlist, notes and filter (migration 1360 joins notes and moves views).
- R90B-2 addresses behind words of a CV reach the import: in DOCX after the word, in PDF at the end of the text (`links.go` of doctext and pdftext).
- R90B-3 DECISION: the reset keeps the API keys in the keychain, so that the backup made before it works; the reset dialog now says so.
- R90B-4 the pressed button of a package gets the keyboard focus back (`useFocusBack`).
- Run without a finding: restore of backups of four older schemas in the running server with restarts; bad backup files; the same CV imported twice; DOCX of python-docx, LibreOffice and pandoc; packages with the provider deleted or refusing meanwhile; limits in the settings; 13 dialogs by keyboard.
- Seen, left open: an HTML-only forward from Proton Mail is not read; hidden text of a DOCX is read as text.
- Not tested: restore during a fetch, an import with only some proposals in the UI, a package whose job is merged or hidden meanwhile, cut-off model answers, the theme after a restart, files saved by Word or Google Docs themselves, a real keychain, native file dialogs, macOS and Windows.

Round 89, fixed (tests: `zz_bughunt_r89a_test.go`, `zz_bughunt_r89b_test.go`, `round89b.spec.ts`):
- R89A-1 (from R88B-4) "unsuccessful" said of an upload, a call or in general terms is no refusal (`reUnsuccessful`, `reNotTheirs`, `reWhenSo`).
- R89A-2 (from R88B-3) forwarded threads: "-----Original Message-----" is skipped only below a note of up to 15 words without a head; in HTML only the outermost quote is opened. LIMIT: a longer note of the user above that marker hides the mail below it.
- R89A-3 (from R88A-1) a CV is Turkish by its headings, not by an "Eğitim ve Araştırma Hastanesi" in it.
- R89A-4 (from R88B-1) postings without a text are left out of the rotation and of the messages on the card (`hasText`).
- R89A-5 (from R88A-2) an outage is not blamed on the postings because one was scored before it (`scoreFailure.others`).
- R89A-6 (from R88B-2) of a PDF field the value is read, the drawing only of a choice or without a value.
- R89A-7 (from R88B-2) a damaged list of annotations does not cost the CV; values count towards the limit of the forms.
- R89A-8 (from R88A-3) a second "görüşmeniz" in the sentence can be the one ahead.
- R89-12 (found by the test of round 79, now and then under load) a posting read by hand while the last calls of a stopped batch were running took away the note that the batch had stopped.
- R89B-1 a feed posting closes only when answers came without it for 7 days (`job_sources.missed_at`, migration 1350) and it was not seen for 30.
- R89B-2 numbers with decimals take a comma (`DecimalInput`): "2,5" became 25.
- R89B-3 an application to a copy that was merged since counts in the funnel and on the company card (`triedStates`).
- Run without a finding: a backup there and back with a merged job, interview, letter and file; views; eight screens at 900x600; the language switched with an unsaved edit; five packages in a row; a CV with a Cyrillic and Arabic name.
- Not tested: restore in the running app and of an older schema, packages with a provider while their job closes, a CV import with the profile being edited, the reset in the settings, real files of Word, LibreOffice and Canva, signed files, the real webviews, macOS and Windows.

Round 88, fixed (tests: `zz_bughunt_r88a_test.go`, `zz_bughunt_r88a2_test.go`, `zz_bughunt_r88b_test.go`, `zz_bughunt_r88c_test.go`, `round88a.spec.ts`):
- R88A-1 (from R87B-2) grades of Turkish CVs under "GANO", "Not Ort.", "mezuniyet notum": a CV with "eğitim" or "deneyim" in it is a Turkish one.
- R88A-2 (from R87B-1) one posting that always fails is no longer shown as a provider that does not answer (`heldBack`, `autopilot.waiting.posting`).
- R88A-3 (from R87A-2) an interview that "tamamlandı" or "sona erdi" is no appointment, whatever "yapılacaktır" after it.
- R88A-4 (from R87A-6) the feed that named a pay does not correct what the AI read or the user set.
- R88A-5 (from R87B-7) "Nurse - Berlin" and "Nurse - Hamburg" with one text under the heading "Nurse" are one posting. Two languages under a heading of neither stay a list.
- R88A-6 "davetimizi kabul edip / ederek ... için teşekkür ederiz" is thanks as "kabul ettiğiniz ve" is.
- R88A-7 (from R87B-5) in the tracker table steps without a date come before rows without a step.
- R88B-1 postings without a text no longer use the autopilot's daily readings, nor are they dropped: they wait for a fetch that brings one, up to 7 days (`withText`).
- R88B-2 without pdftotext the typed values of a PDF form are read too (`walker.fields`); they stand after the text of their page.
- R88B-3 forwarded mails: "İLT:", a line of the user above "-----Original Message-----" or "İletilen ileti", quoted lines of Apple Mail.
- R88B-4 "your application for the <long title> position was unsuccessful".
- Open, low: a SmartRecruiters board that was renamed closes its jobs while the source looks fine (same answer as an empty board); "decline our offer" reads as an offer; "Can you come in for an interview on Thursday?" above a quoted reply is missed; the error for a bad board name does not say that Ashby allows a space; replies in German are not read (documented).
- Run without a finding: 288 simulated runs of the autopilot over 6 days with outages, faulty postings and restarts; the autopilot switched off and on during a run; a package with a 429 in the middle; the same page sent twice by the extension; encrypted, scanned and rotated PDFs; about 50 English mails; views with a source that is gone.
- Not tested: creating and renaming views in the running app, inbox selection after a fetch, boards failing for days, restore with letters, documents and merged jobs or while something runs, PDFs with unusual fonts, a profile change while a posting is held back, a locked real keychain, macOS and Windows.

Round 87, fixed (tests: `zz_bughunt_r87a_test.go`, `zz_bughunt_r87a2_test.go`, `zz_bughunt_r87b_test.go`, `round87a.spec.ts`, `round87b.spec.ts`):
- R87A-1 (from R86A-3) mails: only what stands before the first word of thanks makes it thanks in advance; "memnuniyet / mutluluk duyduk" are thanks.
- R87A-2, -4 (from R86A-3) "görüşmeniz 5 Ocak öğleden sonra ... yapılacaktır" is an appointment, up to 14 words; "özgeçmişiniz havuzumuzda olacaktır" and "geri dönüş ... yapılacaktır" are none.
- R87A-3 (from R86A-3) a request that ends with "teşekkür ederiz" is a request, unless something done is thanked for.
- R87A-5 longer references of postings ("KLINIKUM-PFLEGE-2026-077", "PFLEGE077", "KÖLN-077") up to 40 characters; both addresses must have one (`twoPostings`).
- R87A-6 (from R86A-1) `field_src.salary_feed` names the feed a pay came from; that feed alone corrects it.
- R87A-7 (from R86B-4) the extension link is tried again after a keychain error too, when its status is asked for.
- R87A-8 the CV import knows a LinkedIn address with a country or a query.
- R87B-1 an outage that began at the last job of a scoring batch dropped that job for good: each failure that counts needs an answer since the one before (`unscored`). DECISION: after 8 failures a posting is tried every 2 hours, as such calls are not counted.
- R87B-2 a grade without a scale gets one only in a Turkish or English CV and where it is plausible; else it is left out ("Note: 1,7" was "1.7/4").
- R87B-3 an empty SmartRecruiters board is not said to work: the name may be wrong.
- R87B-4 Ashby boards with a space in their name ("Flock%20Safety").
- R87B-5 the tracker shows a next step without a date.
- R87B-6 mother tongue in German, French, Spanish, Italian, Portuguese, Dutch and Swedish CVs.
- R87B-7 a page with several different postings and none of them named is not stored as its first one.
- Open, low: a search of more than 1,000 words ending in "+" or "#" is an SQL error; "nurse -senior" does not exclude (not promised).
- Not tested: a key deleted in a real keychain, the autopilot switched off during a run, the budget running out between package sections, saved searches created and opened again, the extension with the same page twice or other encodings, encrypted, scanned or very large PDFs, renamed boards, bulk actions and undo in the inbox, English mails, macOS and Windows.

Round 86, fixed (tests: `zz_bughunt_r86a_test.go`, `zz_bughunt_r86b_test.go`, `zz_bughunt_r86c_test.go`, `round86a.spec.ts`, `round86b.spec.ts`):
- R86A-1 a feed fetched after the employer's board no longer writes its amounts beside the employer's pay text (`takeSalary`).
- R86A-2 (from R85B-1) a pay taken from a merged copy stays marked so when a feed is fetched.
- R86A-3 (from R85A-2) "görüşmeniz ... yapılacaktı" and what is said about an interview are no invitation of now (`appointmentAhead`). The rule for "kabul ettiğiniz ve ... için" is simpler: a word of thanks after it is thanks, unless in advance or under a condition ("tıklarsanız memnun oluruz").
- R86A-4 (from R85A-3) "PFLE-077", "KH-PFL-077" and "77 (2026)" in "refid" are numbers of postings: up to 20 characters in groups of digits and letters. DECISION: in doubt two jobs, never one that overwrites the other.
- R86A-5 (from R85B-1) a kept job whose own pay is gone takes that of its merged copy.
- R86A-6 (from R85A-4) a job starred just before the list of the saved ones is opened appears in it.
- R86A-7 a reminder mark two merged copies have stays when one of them leaves.
- R86B-1 the CV import knows a link of the profile in any spelling (`linkKey`).
- R86B-2, -3 closing the wizard asks while the CV is read, and when preferences are not saved.
- R86B-4 the extension link tries a busy port again: each minute, and when the settings are opened.
- R86-8 (from R84-8, found by an older test that failed now and then) of several quick deadline choices the refused last one stayed on the screen.
- Run without a finding: plain-text CV against the PDF, the extension with pages of 1 to 20 MB, table sorting with two rows, interview dialog, endings and comments of YAML files, contact line with right-to-left names.
- Not tested: autopilot during sleep or with a failing provider, a provider changed during calls, a key missing in a real keychain, one section rewritten while its job is merged or hidden, the same page sent twice by the extension, tracker with many rows, contacts, damaged DOCX files, merges made before migration 1340, macOS and Windows.

Round 85, fixed (tests: `zz_bughunt_r85a_test.go`, `zz_bughunt_r85b_test.go`, `zz_bughunt_r85c_test.go`, `round85a.spec.ts`, `round85b.spec.ts`):
- R85A-1 (from R84A-2) "kabul ettiğiniz ve görüşmek için zaman ayırdığınız için teşekkür" is thanks; so is a list with commas.
- R85A-2 (from R84A-2) without a word of thanks "kabul ettiğiniz ve ... için" is no look back; "görüşmeniz ... yapılacaktır" is an invitation of now; "will greatly appreciate" is a request.
- R85A-3 (from R84A-1) "2026-0077", "R77" and "77/2026" in "refid" are numbers of postings too.
- R85A-4 a state stored late goes by the filter of now, for the row and for the counts.
- R85A-5 (from R84B-5) "strengthen" keeps questions and proposals that arrive while another variant is in use; they are checked when the dialog is opened.
- R85A-6 (from R84A-4) an undone merge takes back only the reminder marks it had brought (`job_merges.reminded`, migration 1340), also after a chain.
- R85B-1 the pay of a merged copy goes to a kept job that names none, and back with the undo (`fillSalary`, source "copy"). Known limit: a pay the copy changes later is not passed on.
- R85B-2 a second YAML document in a profile or source file is an error with its line (`internal/yamlone`): it was dropped, and deleted by the next save.
- R85B-3 the contact line of the CV breaks between two items; only one wider than 15 cm breaks inside.
- Run without a finding: restore during a fetch and a scoring run, merge and undo during a fetch, saved views, notes and drag during a fetch, quick template changes, calendar text in four time zones, long names in PDFs.
- Not tested: midnight or a time zone change in a running app, autopilot settings after a restore, native file dialogs, regeneration of one section during a merge, the profile changed during a CV import or translation, table sorting and contacts, DOCX, extension with its port in use, macOS and Windows.

Round 84, fixed (tests: `zz_bughunt_r84a_test.go`, `zz_bughunt_r84b_test.go`, `round84a.spec.ts`, `round84a2.spec.ts`, `round84b.spec.ts`):
- R84A-1 (from R83A-1) two "refid" that are both plain numbers are two postings, whatever other number is in the address: the second overwrote an applied job.
- R84A-2 (from R83A-3) "kabul ettiğiniz ve ... için" is thanks after a "-diğiniz" or before any word of thanks; a request after "-mek için", or with "şimdiden". "Grateful if you accepted" is a request, "will always be grateful for" is not (`thanksOrTask`).
- R84A-3 a save that ends late reloads the list with the filter of now (`useJobs` `reloadNow`).
- R84A-4 (from R83B-4) an undone merge takes the copied reminder marks back.
- R84A-5 (from R83B-5) the exception to the quiet hours goes by the minute.
- R84A-6 a date passed on the way to "–" is not stored.
- R84A-7 the package screen of the kept job shows a package written meanwhile for the merged one.
- R84-8 (found by its own test) two parts of a deadline chosen at once: an older answer put the old month back.
- R84B-1 `profile.ids` is in the backup; a restore adds it to what is there. Known limit: archives made before do not have it.
- R84B-2 only the jobs whose number was confirmed are sent (`Extractable`, `ExtractFiltered`).
- R84B-3 the switches of sources, extension, faithfulness check and CV entries take two quick clicks (`useSwitches`, `useStoredValue`).
- R84B-4 "48.000 bis 55.000 €" is a range.
- R84B-5 the answers of "strengthen" and the proposals of "translate" are kept for each variant.
- Run without a finding: restore during an extraction, inbox keys with late lists, bullet and template or tab changes, 19 salary texts.
- Not tested: restore during a fetch or scoring, bulk selection, merge and undo during a fetch, time zone change and midnight in a running app, very long names in a PDF, undo of a CV import, drag or menu during a refresh, regeneration of one section during a merge, the template select of the CV (no queue, by reading), macOS and Windows.

Round 83, fixed (tests: `zz_bughunt_r83a_test.go`, `zz_bughunt_r83b_test.go`, `round83a.spec.ts`, `round83b.spec.ts`):
- R83A-1 (from R82A-2) another "trk" or "trackingId" is the same page again; "refid" separates two only when no number stands elsewhere in the address; parameters are compared decoded.
- R83A-2 (from R82A-4, -7) a hand-written profile without IDs gets them stored when a variant is made of it: they shifted with what the variant deleted. Known limit: variants made before this version, until main is saved once.
- R83A-3 (from R82A-3) "kabul ettiğiniz ve ... için" looks back only with thanks after it.
- R83A-4 the state of a job set on two screens is stored in order (`lib/jobQueue.ts`: tracker, panel, Today, inbox).
- R83A-5 (from R82A-4) deleting a variant no longer overwrites what main had deleted under an ID.
- R83A-6 the reminder switches are locked until the stored settings were read: each stores all of them. DECISION: they stay locked when the reading failed.
- R83B-1 the deadline in the inbox waits until the arrow keys rest and is saved in order.
- R83B-2 a package written while its job was merged opens under the kept job.
- R83B-3 the CV import keeps its text and proposal for each variant.
- R83B-4 a merge takes along that the user was reminded of the deadline.
- R83B-5 an appointment entered during the quiet hours and over before they end is reminded of at once, and only then. DECISION: the one exception to the quiet hours.
- Run without a finding: export to a full disk, export killed 12 times, 10 backups during writes.
- Not tested: restore during a fetch or scoring, inbox bulk actions during a fetch, drag or menu during a refresh, a variant switched with unsaved changes, bullets edited during a regeneration, the autopilot summary around midnight, `ExtensionSection` and `TypstSection` switches (no queue, by reading), macOS and Windows.

Round 82, fixed (tests: `zz_bughunt_r82a_test.go`, `zz_bughunt_r82b_test.go`, `round82b.spec.ts`, `round82b2.spec.ts`):
- R82A-1 (from R81A-5) the readability check hung on a right-to-left title that starts with an emoji of two signs; words with a zero-width joiner (Persian) are read.
- R82A-2 (from R81B-2) "?id=77;lang=tr" and "?refid=77" may be the number of a posting: another number is another page (`samePage`). Open (low): with the same title too they are still one job (`pageKey`, as before round 81).
- R82A-3 (from R81A-1) thanks "ve ayırdığınız zaman için", "ve ilginiz için" look back; "we would really appreciate you accepting" and "bildirmeniz için" ask (`reAsks`).
- R82A-4 (from R81B-1) deleting a variant keeps back its IDs too.
- R82A-5 (from R81B-1) a sentence typed again does not get the ID that a strengthened one says it replaces.
- R82A-6 (from R81A-2, R81A-4) a board added again without a name has the name it had; a job shared with the listed source keeps its name and note.
- R82A-7 (from R81B-1) an entry written into profile.yaml with an editor gets no ID of a deleted one.
- Pattern of R82B-1 to R82B-6: two saves sent at once are stored in any order (the store has one connection, `database/sql` gives it to a random waiter). Seen only with delayed requests. Class fix: `lib/useQueue.ts` (`useQueue`, `useStoredValue`), or `SettledSelect` for lists.
- R82B-1 autopilot switched off, then "Save" before the answer: it was stored as on. The form takes `enabled` from the store.
- R82B-2 two quick moves of one card: one after the other, and the board is read again after the last.
- R82B-3 reminder switches; R82B-5 the refresh interval; R82B-6 automatic extraction, keep in background, daily update check.
- R82B-4 the open panel reads the job again when its card has been stored in another column.
- Not tested: tracker bulk actions and menus during a refresh, a variant switched in the browser, a CV import that ends while the page is open, PDF download in the browser, restore during a fetch, an export killed midway, time zone change of a running app, macOS and Windows.

Round 81, fixed (tests: `zz_bughunt_r81a_test.go`, `zz_bughunt_r81b_test.go`, `zz_bughunt_r81_test.go`):
- R81A-1 (from R80A-2) "we would appreciate you accepting" and "kabul ettiğiniz ve ... bildirmeniz için" are invitations, not thanks.
- R81A-2 (from R80B-2) a board added again renames its jobs only when a name was typed and it is the same board (`SameBoardAsBefore`; "a.b" and "a-b" share a slug). Boards removed before this version are not known: no rename.
- R81A-3 (from R80B-2) the rename reaches the search index.
- R81A-4 (from R78B-2) a job that the listed source of the same board has too keeps the name used there.
- R81A-5 (from R80B-5) the readability check compares right-to-left names word by word (lam-alef, hyphen, brackets, vowel signs, two scripts).
- R81A-6 (from R80A-6) the total counts the jobs of a removed own source for the listed one that still has them.
- R81A-7 (from R80B-1) a note on a source that hides the employer is not shown on the employer of a merged copy.
- R81B-1 and PF-2 the ID of a deleted entry or sentence is given only to the same one again (`internal/profile/retired.go`, file `profile.ids` next to the profile, hashes only; part of a backup since round 84): an old package printed the work at one employer under the next.
- R81B-2 a page added again under another spelling of its address (campaign, "www.", final slash) is the same job (`usedAddress`).
- R81B-3 the autopilot card says that no provider is chosen for reading (`CanExtract`).
- Not tested: the tracker and the profile editor in a browser (two quick moves of a card: `TrackerPage.move` does not serialise its saves, by reading), page intake over HTTP and in a real browser, backup of an older schema, autopilot around midnight, macOS and Windows.

Round 80, fixed (tests: `zz_bughunt_r80a_test.go`, `zz_bughunt_r80a_mail_test.go`, `zz_bughunt_r80b_test.go`, `round80a.spec.ts`, `round80b.spec.ts`):
- R80A-1 (from R79B-1) Youthall reads only changed pages again; every page still in the sitemap now counts as seen (`TouchJobs`).
- R80A-2 (from R79A-3) "kabul ettiğiniz ve zaman ayırdığınız için", "ettiğinizden dolayı", "appreciate you accepting", "for kindly accepting" look back.
- R80A-3 (from R79A-1) copies kept apart stay so when the opening gets a new posting id (`CopiesApart` returns own keys too).
- R80A-4 (from R78B-2) a posting that is gone also ends for the source of the same board that is off or removed, when the two copies are separate (same source id and URL).
- R80A-5 (from R79A-6) after "+" or "karşılanır" the allowance may be the share itself: DECISION, it stays unread. Only "dahil", "hariç" and "ayrıca verilir" make the share the pay.
- R80A-6 (from R79A-5) the total of the source list counts every job once (`OwnCount`).
- R80A-7 (from R79B-2) another sort order of a saved view still shows that view.
- R80B-1 the card and the interview preparation of a kept job show the notes on merged copies' employers (`MergedNotes`); the note itself does not move, so an undo needs nothing.
- R80B-2 a board removed and added under another name takes its note and watchlist entry along (`RenameEmployer`); two notes are joined.
- R80B-3 closing the wizard asks when the reading of a CV was not accepted.
- R80B-4 a refusal that arrives after the provider or route was changed ends no run (`Manager.Revision`).
- R80B-5 the readability check finds right-to-left names that the extractor returns the wrong way round.
- Not tested: a provider replaced during a package, notes in backup and restore, letter PDF with unusual data, bulk actions in the tracker, odd payloads to the extension endpoint, macOS and Windows. Open (low): after hiding a job in the tracker panel or removing a company the focus is on the page.

Round 79, fixed (tests: `zz_bughunt_r79a_test.go`, `zz_bughunt_r79b_test.go`, `round79b.spec.ts`):
- R79A-1 (from R78B-2) copies of one opening that both sources stored before the shared key stay two (`CopiesApart`): the one applied to does not close. Replaces the last sentence of R78B-2.
- R79A-2 (from R78A-7) `FollowingSeen` looks at the last 30 days only. Known limit: a page first looked at within them that was open all along loses its reminder.
- R79A-3 (from R78A-1) "by accepting the calendar invitation", "kabul ettiğinizi bildirin", "davet edilen adaylar arasındasınız" invite; only "for accepting", "ettiğiniz için" and past endings look back.
- R79A-4 (from R78B-4) `viewed_ids` holds every job with the lowest score, in the view or not: one shown again or back online is not new.
- R79A-5 (from R78B-2) the source list counts shared jobs for both sources; the total counts them once.
- R79A-6 (from R78A-4) "%30'u yemek ücreti dahil/hariç/ayrıca/+" is a share again (`reBeside`).
- R79B-1 an undated job no scan has seen for 60 days is marked as old, not closed (removed, switched-off or failing source); never one added by hand.
- R79B-2 a saved view is marked as looked at only while the window is visible and the list shows that view; on the return the badge first tells what came.
- R79B-3 while a provider is replaced a background call gets the old address with the old key, never a mix.
- DECISION R79B-4 answers paid before are used again after a change of the address: the same model behind another gateway is not paid twice. Known limit: generic model names ("default"). The embedding cache works the same way.
- Not tested: adding a company through the UI against a server, a provider replaced during a real batch, company pages, menus and tracker board by keyboard, macOS and Windows.

Round 78, fixed (tests: `zz_bughunt_r78a_test.go`, `zz_bughunt_r78b_test.go`, `zz_round78_test.go`, `round78a.spec.ts`, `round78b.spec.ts`):
- R78A-1 (from R77A-1) the usual thanks for accepting an invitation look back (`reLooksBack`); the refusal after them counts.
- R78A-2/3 (from R77B-1) a batch dropped after a refusal is "stopped", not "finished". A refusal of a call from before the last queueing (`Pipeline.batch`) drops nothing. A posting asked for by itself is still tried, so it shows its own error.
- R78A-4 (from R77A-5) "%20'si yemek yardımı", "yol ücreti", "ek ödeme", "harcırah" are no pay.
- R78A-5 (from R77B-4) `Letter.NoteChanged`: a note typed after the letter was written never becomes its ground.
- R78A-7 (from R77A-4) `FollowingSeen`: no "expected to open" for a following window whose page opened early.
- R78B-1 one mail the server refuses is skipped; its batch is read one by one. DECISION: it is passed only when a later one was read, or when it is the single last one and others were read in this check; else the server may be busy and the next check asks again. The user is not told of a skipped mail.
- R78B-2 a board added as a whole shares its canonical keys with the listed, country-limited source (`KeySlug`): one job, open while either source has it. Postings of a source that is off or removed end with the other one. Copies stored before stay separate until the next fetch, then the user's copy closes.
- R78B-3 a day more than about half a year away (or 60 days in another year) names its year (`whenLabel`).
- R78B-4 a saved view with a lowest score keeps the jobs seen in it (`viewed_ids`, migration 1330), so one scored later is new. Views by level or city still count by collection only.
- REJECTED R78A-6 undo of a merge stored by 4b6177f: that version was never released (as in round 64).
- Not tested: native dialogs, a provider replaced during a run, adding a company through the UI, keyboard-only paths, macOS and Windows.

Round 77, fixed (tests: `zz_bughunt_r77a_test.go`, `zz_bughunt_r77b_test.go`, `round77b.spec.ts`):
- R77A-1/2/3 (from R75A-2/3, R76A-1) `invitesToday` turned round. DECISION, replaces that of R75A-2/3: a sentence read as an invitation is one of today unless `reLooksBack` finds a word of the past; then only a present form that really invites wins. An unusual way to speak of the past beside the refusal of a similar title may show an interview.
- R77A-4 (from R76A-5) `FollowingWindow`: the stated window after one without a last day has its notice and stands in the calendar.
- R77A-5 (from R75A-1) "%30'u yemek + yol" is a share; meals and travel are the amount only after "kadar/tutarında".
- R77B-1 a refused key or an empty balance ends the batch of readings (`dropWaiting`); the rest goes back to its status. The autopilot's items stay, it has its own budget.
- R77B-2 "Match" takes the jobs never looked at first (`MatchTargets`). Not done: the question does not name the rest of a list over 2,000.
- R77B-3/4 the motivation note is kept by "Prepare without AI" and saves itself in the letter tab (`SaveNote`); `WrittenFrom` keeps the ground of the letter's text.
- R77B-5 interview questions made after a merge keep the star when it is undone.
- Not tested: anything behind a native dialog, a provider replaced in Settings during a run, SIGKILL during a backup, a next step deleted or done, IMAP, macOS and Windows.

Round 76, fixed (tests: `zz_bughunt_r76a_test.go`, `internal/instance`, `round76a.spec.ts`, `round76b.spec.ts`):
- R76A-1/2/3 (from R75A-2/3) `invitesToday` has three steps: a present form ("would like to arrange", "davetlisiniz", "bekliyoruz") counts now whatever else the sentence names; "have been invited"/"davet edildiniz" only without a word of the past; the rest looks back. Past forms are taken out first ("were happy to invite", "istemiştik").
- R76A-4 (from R75A-1) "%30'u + yemek + yol" is a share again; only "%10'u (kadar) prim" is none.
- R76A-5 (from R75A-8) a window goes on until this year's has opened, though its last day is known.
- R76A-6 (from R75A-5) `alike`: a comment follows an entry without ID that was edited, not one that took its place. DECISION: a plain value edited in place (a city) sends its comment to the end.
- R76A-7 (from R75A-6) empty lines typed in the raw tab are no edit; `keepComments` renders to a fixed point.
- R76B-1/2 (reopens MN-2) `internal/instance`: a file lock and a socket in the data folder. A second start on Linux and macOS shows the first window and ends; one that meets a closing app waits up to 20 s. DECISION: where locks do not work the app starts as before.
- R76B-3 the wizard offers a city, title or country only once (`ui.onboardingOffered`); another value found later is offered again.
- R76B-4 `whenLocaleSaved` covers the language stored on the first launch.
- Not tested: showing the first window from the real tray, two starts on macOS, SIGKILL during an autopilot run, a backup or a restore, provider changed during extraction or scoring, delete/merge/undo in the UI.

Round 75, fixed (tests: `zz_bughunt_r75a_test.go`, `zz_bughunt_r75b_test.go`, `round75a.spec.ts`, `round75b.spec.ts`):
- R75A-1 (from R74B-4) "%20 üzerinde" is above the minimum wage, no share of it; "%10'u kadar prim" is no pay.
- R75A-2/3 (from R74A-1) `invitesToday`: beside the refusal of a position with a similar title only a sentence that invites now goes before it. DECISION: in doubt it looks back and the mail stays a refusal.
- R75A-4 (from R74A-8) `ofOtherSkill` knows other skills by a closed list. DECISION: in doubt a level belongs to the language; an unlisted tool beside a language may show a gap that is none.
- R75A-5 (from R74B-6) `keepComments`: comments behind one-line lists, entries told apart by ID, address or name; whatever the library drops goes to the end (`missing`).
- R75A-6 (from R74B-6) the raw YAML tab counts a changed comment as an edit and keeps it over a change of tab (`Render(p, written)`).
- R75A-7 (from R74A-6) no CV in the other language and no LinkedIn text from a variant that cannot be read.
- R75A-8 (from R74B-5) last year's window without a last day does not come back once this year's has begun.
- Same class: `fitPreset.ts`, the tech pack of the sources and `techPack` ignore preference values the app does not know.
- R75B-1 "45.000 TL / 1.500 USD" is no range. Not done: jobs stored with such a range keep it until the posting is fetched again.
- R75B-2 `notify` checks the hard filters with the profile of now; an old score alone is no reason to say nothing.
- R75B-3/4 a plan can be ticked while another is written; the open plan follows the language and the profile.
- Test only: `TestImportRestoresDataAfterRestart` relied on two backups made in the same second.
- Open, low: a reading queued in the moment the autopilot is switched off (before `setStage`) is dropped but not given back to the daily limit.
- Not tested: killing the app during an autopilot run, provider changed during one, several clip requests at once, macOS and Windows.

Round 74, fixed (tests: `zz_bughunt_r74a_test.go`, `zz_bughunt_r74b_test.go`, `round74b.spec.ts`, `comments_test.go`, `stop_test.go`):
- R74A-1/2 (high, from R73A-1) `OutcomeFor`: when the refusal names a title like that of the job (`akin`), or the job beside another one, an invitation of the past (`reRecalled`) does not go before it; "we invited you, but <nothing recognised>" is no invitation.
- R74A-3 (from R73A-2) `verbBy`: closed list of adverbs, "to <verb>" only after `goesTo`, the whole group after "by", "told me who"; Turkish causatives and clauses with a subject of their own. The decision of round 73 stands: a missed yes is accepted.
- R74A-4 (from R73B-4) `Runner.unpaid`: a reading dropped without a call goes back to the daily limit.
- R74A-5 (from R73A-5) an alert of a closed job the user keeps (saved, applied ...) is known. R74A-7 the undo of a merge marks only when the text changed.
- R74A-6 a package whose variant file cannot be read says so; no new letter, answers or PDF until the file is corrected.
- R74A-8 `SpeaksAt`: a part with a level that names another skill is left out (`ofOtherSkill`).
- R74B-1/7 switching the autopilot off takes back what waits (`stopReading`) and gives the calls back; scoring and notification follow the settings of now.
- R74B-2 `ownIDs`: an ID used twice in profile.yaml stays with the first, the later block gets a new one.
- R74B-3 a preference value the app does not know excludes nothing (`WantedEmployment`, `WantedRoles`, `WantedSeniority`).
- R74B-4 a share of the minimum wage ("%30'u", "yarisi", "1/3'u"). R74B-5 a programme that opened in December without a last day stays open over New Year (180 days).
- R74B-6 `keepComments`: comments in profile.yaml survive a save; those without a place move to the end.
- Open, low: a scoring batch under way when the autopilot is switched off ends (at most the daily limit); a posting the user asks to read while the autopilot has it queued counts as the autopilot's and goes with the switch; "Tagessatz 500 EUR" is read as monthly; a garbage vardiya.db ends the start with a message on stderr only.
- Not tested: edits during a fetch in the UI, autopilot restart half way, contradictory insights data, read-only folder, macOS and Windows.

Round 73, fixed (tests: `zz_bughunt_r73a_test.go`, `zz_bughunt_r73b_test.go`, `round73b.spec.ts`):
- R73A-1/6 (high, from R72B-1) `OutcomeFor`: a refusal is that of another position only when it names one of a known field with the word for a position (or as the label of a line); the exact title goes before a similar one; ", but" splits a sentence. In doubt the mail stays a refusal.
- R73A-2/3 (high, from R72A) `verbBy`: a verb counts only with the speaker as subject, or without one after a clause of the speaker; there is no list of persons in English any more. DECISION: in doubt a yes to two verbs is not taken. A missed yes costs only the words of the question, the answer itself stays evidence. Do not report missed confirmations of unusual wording again; a wrong yes is a bug.
- R73A-4 a merge or its undo that changes the text marks score, package and preparation as old (`markRewritten`). Not done: reading the posting again (extraction) after it.
- R73A-5 an alert of a posting known only as closed can be added. R73A-7 the full text goes before that of an alert also with several copies; the undo goes back to the job's own text.
- R73A-8 (from R72A-4) the level of another skill beside a language is not that of the language.
- R73B-1/2 a package belongs to its variant (`Engine.profileOf`): text, checks, answers and exports use that variant while its file exists. Only a new CV moves it to the variant in use. Changed intent: `variant_test.go`.
- R73B-3 no notification for a copy merged during the run. R73B-4 `Store.PutAway`: queued work for a job hidden or merged since is dropped before the call; what was so when it was asked for is done.
- R73B-5 Escape in "Edit fields" gives the typed text up.
- Open, low: the first Escape with the command palette over a question answers the question; one unbroken word of over 100 characters runs off the page of the PDF; an alert preview takes about 15 ms per posting with 20,000 jobs.
- Not tested: autopilot in the real UI, edits during a fetch, variant switch during a score run, file dialogs, macOS and Windows.

Round 72, fixed (tests: `zz_bughunt_r72a_test.go`, `zz_bughunt_r72b_test.go`, `round72a.spec.ts`):
- R72A-1/2/7 (high, from R71A-2) `verbBy` follows the subject from clause to clause; only a person or a name as subject (or after "by") makes a verb somebody else's. Turkish verbs go by their personal ending (`turkishBy`). Change these three together.
- R72A-3 (from R71B-1) a field whose save failed can be sent again unchanged.
- R72A-4 (from R71A-3) `SpeaksAt`: a term that names one language is not split at "and".
- R72A-5/6 (from R71A-6) `doc.Origins` replaces `doc.From`: all copies of a chain, each with a sum of its data; one worked on since stays.
- R72B-1 (high) `emailimport.OutcomeFor`: a mail that refuses one position and invites for another. Open, low: with both tracked, only the refusal is recorded.
- R72B-2 `Pipeline.KnownPosting`: an alert finds a posting that came by the extension or from the list of the site.
- R72B-3 a merge replaces the text of an alert mail by the full posting (`old_text`, migration 1320, for the undo). Not checked: whether score and extraction are renewed after it.
- R72B-4 the heading of a dialog that is not shown is no title (attributes and inline style only; dialogs hidden by a CSS class are still open). R72B-5 UTF-16 mail files.
- Not tested: variant switch with open dialogs, autopilot while jobs are merged, PDFs with unusual values.

Round 71, fixed (tests: `zz_bughunt_r71a_test.go`, `zz_bughunt_r71b_test.go`, `zz_bughunt_r71c_test.go`, `round71a.spec.ts`, `round71b.spec.ts`):
- R71A-1 (high, from R70B-2) `Relocalize` filled one map under two `sync.Once`: concurrent first reads could end the process. Each table has its own `sync.OnceValue`.
- R71A-2/7 (high, from R70A-1) `verbBy`: with two verbs asked, each must be the user's own by its clause ("I wrote it, my colleague maintained it"); more past forms.
- R71A-3 (from R70A-4) `SpeaksAt` compares also languages the filter does not know, part by part; joined by "or" one is enough.
- R71A-4 (from R70A-3) a finished degree with an unknown name gives "unknown", never "not eligible".
- R71A-5 a plan made again replaces its old version on the screen.
- R71A-6 (from R70B-3) a preparation made from a merged copy's one remembers it (`doc.From`); deleting it deletes both. Preparations saved before this version have no `From`.
- R71A-8 CV import and skill groups use the language aliases of `textnorm`.
- R71B-1 `DraftInput`: a run in the background does not replace text being typed in "Edit fields"; a half chosen deadline stays too (that part has no test).
- R71B-2 a CV regenerated while the variant is switched keeps the answers of its own variant.
- R71B-3 a package of a deleted variant says so when its answers differ from the active profile; they are not replaced.
- Open, low: `Relocalize` leaves the date format inside "deadline passed"; keyword "English or Korean C1" is shown as a gap (also before); about 13 ms per saved view with 8,000 jobs.
- Not tested: mail import and reply mails driven in the UI, variant switch with open dialogs, autopilot while jobs are merged in the UI.

Round 70, fixed (tests: `zz_bughunt_r70a_test.go`, `zz_bughunt_r70b_test.go`, `zz_bughunt_r70c_test.go`, `relocalize_test.go`, `round70b.spec.ts`):
- R70A-1 `oneOfTwo`: irregular verbs come from a table (`irregular`), not from first letters; short verbs match with a verb ending; "and my colleague ..." is no yes to both.
- R70A-2/8 refreshed answers are stored when read (`Store.ReplaceAnswers`, compare and set, `updated_at` kept); an answer the source no longer has keeps its source and follows it again.
- R70A-3 `Graduate` needs a degree with a known name. R70A-4 `match.SpeaksAt`: levels per language as the filter reads them, without its slack; an open level is no gap.
- R70A-5 a posting rewritten during a model call leaves the new part marked (`store.Rewritten` against the text of the prompt). R70A-6 no notices once the job is applied in the tracker.
- R70A-7 aliases (Hollandaca, Mandarin, ...) and more languages in `textnorm`; use `LanguageNames`. The filter's own `langKeys` still knows ten languages only (open, low: others stay unknown).
- Correcting a bullet by hand ends "posting rewritten" for the CV, as for the letter.
- R70B-1 `ApplyPending` makes a backup of the live data right before a restore or reset, also in a repeated run; when it cannot, nothing is replaced and the change stays staged.
- R70B-2 `i18n.Relocalize` reads stored app texts in the language of today: filter details, "no evidence" notes, notes of form answers. Open, low: summaries and skip reasons of autopilot runs, the unknown employer of Youthall.
- R70B-3 `DeletePrep` deletes only the preparation shown. R70B-4 `AnswerItem.Open`: empty because the sources had nothing; filled later. Packages from before stay as they are (it is unknown who emptied them).
- R70B-5 a learning plan made while another one was opened is told, with "Open".
- R70C `Pipeline.publish` is serialised: older counts could arrive last and leave "running" on the screen. Fetch and match progress send outside their lock too, but not their last word.

Round 69, fixed (tests: `zz_bughunt_r69a_test.go`, `zz_bughunt_r69b_test.go`, `round69b.spec.ts`):
- R69A-1 `Keywords`: Insights is asked only for languages (at the level asked for, `match.LevelAsked`) and licences; its alias groups ("SAP FI" = "SAP MM") prove no claim. Names in brackets count.
- R69A-2 the ATS check looks only for terms that stand literally on the CV.
- R69A-3/4 `EarlierDegreeYears` counts first degrees beside any later study; a higher degree without dates makes the graduation year unknown; `profile.Graduate` gives programmes the finished degree beside a running study.
- R69A-5 languages of a posting are compared in Turkish and English (`textnorm.SpokenLanguage`).
- R69A-6 `Stated.class` has the class year of every study. R69A-7 `PromptText` names every study of which something is known.
- R69A-8 `oneOfTwo`: articles, short words, two irregular verbs.
- R69B-1 bank and profile answers of a package not sent yet follow their source when it is loaded (`Engine.load`); not in another variant.
- R69B-2 `posting_changed` (migration 1310) on packages (per part: 1 CV, 2 letter, 4 answers) and interview preparations, set where `rewritten` is found.
- R69B-3 `Letter.ProfileVersion`; `View.Notices` are derived each time and always shown.
- R69B-4 `.vardiya.json` in an application folder has the hashes of the written texts; an edited file is renamed "name (1).txt" first. PDFs are not covered.
- R69B-5 a restore keeps files of `sources/` and `profiles/` that no backup holds (`keepOthers`), except `<variant>.yaml.bak`.
- R69B-6 "no provider" names the task class as Settings do. R69B-7 `postedIso`: a posting day without a time is that day in every zone.
- Open, low: raw SQLite text when the database is locked; many rewrites of up to 3 words each are never told.

Round 68, fixed (tests: `zz_bughunt_r68a_test.go`, `round68a.spec.ts`; B: `zz_bughunt_r68b_test.go`, `round68b.spec.ts`):
- R68A-1/2 `oneOfTwo` replaces the pattern `joined`: names of several words, Turkish endings, "ile" as "with", two verbs. An answer that repeats one of two joined things confirms neither beyond its own words.
- R68A-3 a chain merge does not fill a deadline the user emptied.
- R68A-4 Tracker: an action's error is kept apart from the load error. R68A-7 no reload on return while a moved card is being saved.
- R68A-5 `rejudge` marks the autopilot row (`profile_version = '?'`), so a job whose excluding condition went is looked at again (7 days).
- R68A-6 of the languages only those go that the lost quote names, or that the new text names no more.
- R68A-8 `HasWork` sees a changed profile; jobs looked at again are not counted among the new ones.
- R68B-1 `GraduationYear`: a study under way without an end date has no known year; an older school no longer supplies it (filter and prompt).
- R68B-2 `profile.Studies`: each study under way is checked for itself (class year, final year, graduation, programmes); one that fits is enough.
- R68B-3 `Keywords` asks `insights.ProfileSkills` before it calls a term a gap (languages, licence classes, "ileri düzey Excel").
- R68B-4 `ProgramYears` of an associate degree is 2.
- R68B-5 `profileUnreadable`: Today, package, Insights and the match bar say that profile.yaml is damaged, not empty.
- R68B-6 form answers: field and copy button carry the question as their name.
- Open, low: job notes, bullet, skill, letter and Typst path fields have only a placeholder as their name; CSV, calendar, digest and PDF exports write straight onto the chosen file.

Round 67, fixed (tests: `zz_bughunt_r67a_test.go`, `round67a.spec.ts`; B: `zz_bughunt_r67b_test.go`, `round67b.spec.ts`):
- R67A-1 `joined`: "SAP ve Excel kullandınız mı?" answered "Excel kullandım" or "only Excel" confirms the one named.
- R67A-2 `figures`: a capital at the start of a sentence or with an apostrophe ending makes no name of the figure after it.
- R67A-3 numbered questions lose their number, "1,200" and "1.200" are one figure.
- R67A-4 `PipelineProgress.Stopped`: footer and toast say "stopped". R67A-5 the open job is read again when nothing stoppable is left.
- R67A-6 a chain keeps a deadline whose first copy went offline.
- Stops, failures, retries and autopilot items at random (12 seeds): nothing found.
- Open, low: a stop during a mail import ends only the jobs queued so far; "Definitely", "Exactly", "Var" are no yes; "7/24" or "360-degree" in a question drops it.
- R67B-1 `dropUnquoted`: class years, GPA, graduation window and languages go when their quote left the text. A value of the user stays.
- R67B-2 `AutoSince`: automatic extraction catches up what earlier runs left, back to the moment it was switched on or the last stop, 7 days at most; of jobs the provider failed, 20 a run.
- R67B-3 `autopilot_jobs.profile_version` (migration 1300): a changed profile looks again at the jobs of the last 7 days that only the old one kept out. Rows from before the migration are not looked at again.
- R67B-4 `useReturn`: Tracker and Programs reload on focus and on a new day.
- R67-own-1 a failed job queued again and stopped is "failed" again, with its error (seen as a flaky `TestR67ARandomStops`).
- R67-own-2 `clip.Server.Stop` right after `Start` left the port taken for a moment.
- Open, low: Today takes 2.2 to 2.7 s with 20,000 open unscored jobs (same cause as the entry on 6,000 jobs); the quality scan takes 2.6 s there and also runs with every added page; a hidden job saved from the browser stays hidden without a word; a port taken at start is not tried again; `llm_cache`, `llm_usage` and `embeddings` are never cleaned up.

Round 66, fixed (tests: `zz_bughunt_r66a_test.go`, `round66a.spec.ts`):
- R66A-1..4 root cause: a question that suggested a figure ("50 patients?") made "Yes, for 2 years" undecidable, and every pattern for it broke a neighbour. The prompt now asks open questions and `suggestsFigure` drops the others (questions v4). For older evidence the rule is simple: any figure or amount in the answer takes the question's figures out. DECISION: rows of R65A-4 and R66A that expected the opposite were turned round; do not report "Yes, for 2 years" beside a figure of the question again.
- R66A-5 a comma inside a number or after an opening phrase is no choice.
- R66A-6 `figures`: digits of a name ("B2B", "Office 365", "ISO 9001") are no figures.
- R66A-7 "Of course", "Tabiki", "Takip ettim", "I did every day", "with no help" are a yes.
- R66A-8 without a provider, "Regenerate" first stores text that still waits for the autosave.
- Also: a merge chain hands a copied deadline on at the merge (`nextDeadline`); "Europe" is no currency.
- R66B-1 `Pipeline.Cancel`: extraction can be stopped (footer); waiting jobs get their status back, an answer under way is cut off, the autopilot's items stay (`zz_bughunt_r66b_test.go`, `round66b.spec.ts`).
- R66B-2 `PipelineProgress.Retrying`: footer and job detail give the reason while an item waits for its next try.
- R66B-3 "Revert" in the profile asks first. R66B-4 a source that is off is not counted as failing.
- Open, low: two saved views may have the same name; after a restart the footer says "1 error" without the reason; a full URL as board name gives an English message.
- Open, low: "yüz elli bin" gets no currency; without a provider "Regenerate answers" refills an answer the user emptied; in a chain, a deadline typed into the first copy stays on the middle job.

Round 65, fixed (tests: `zz_bughunt_r65a_test.go`):
- R65A-1 `confirms`: a verb is a yes only when it is the verb of the question; "I did" only at the end of a clause.
- R65A-2 `doubts` no longer hits "medical", "hatırlatmak", "yoklama" or the Turkish "not"; "no problem" and "not only" are no doubt.
- R65A-4 `ownFigure`: a duration or a date in the answer leaves the question's figure alone; "ISO 9001" is a name.
- R65A-6 `currency`: no currency of the question beside another one; the same one asked twice counts once.
- R65A-3 a search site's refresh keeps the mark of a copied deadline. R65A-5 the kept posting's own deadline, read later, replaces the copy's. R65A-8 a republished opening keeps the copy's deadline.
- R65A-7 `keepWritten`: old bank and profile answers go when the profile no longer gives them, new ones come, also after a failed call.
- Also: a deadline the user typed on the copy's day stays; an offline copy does not hide another one's deadline; a chain of merges leaves no foreign deadline.
- R65B-1 `AnswersTab`: texts the user did not type follow the view, and only the user's are saved (`round65b.spec.ts`).
- R65B-2 the inbox detail shows the user's own deadline (`Job.UserDeadline`, filled by `JobService.GetJob` only), the posting's beside it.
- Rejected: a merge stored by round 63 has no mark; that version was never released.
- Open, low: a package's language cannot be changed and a package cannot be deleted; provider connection errors are raw English text; the LinkedIn suggestion stays after CV changes; clearing only the day of a date says nothing; "Only jobs that fit me" keeps its old threshold; the note for a new letter is lost on Back.
- Open, low: "Bakıyordum" is no yes; a programme page with one unreadable check after its closing day is announced as open once more.

Round 64, fixed (tests: `zz_bughunt_r64a_test.go`, `zz_bughunt_r64b_test.go`, `round64a.spec.ts`):
- R64A-1 `ParseClassYears`: the final-year or master's students a posting prefers are not excluded.
- R64A-2 `SrcCopy`: a deadline given by a merged copy is marked; one row of all merges keeps what the job had before; a refresh with its own deadline ends the claim.
- R64A-3 `workMark`, `star_work` (migration 1290): only work done since the merge keeps the star at the undo.
- R64A-4/5 `AnswersOf`: doubt or another figure takes a yes back; "Kullandım" and "I did" confirm; the asked currency goes with the figure.
- R64A-6 `factIndex` of the interview outline uses `Grounds`; `Entail` is told that only the answers are true.
- R64A-7 wizard: a provider without a key that was edited after a test is stored on "Continue".
- R64A-8 a programme that opens again soon after a closing day is announced.
- R64B-1/2 a failed call keeps generated answers but not old pay or notice; a kept older letter is told.
- R64B-3 the CSV has the live address. R64B-4 no opening in the calendar for a programme that is already open.
- R64B-5 `defaults` of a YAML source only fill missing or empty fields.
- Restoring a schema-1250 database: compared by the reviewer, no difference found.
- Open, low: "yüzde kaç?" answered "120" flags "%120"; hand-written evidence "10 → 5 dakika" loses the part before the arrow; `namesTool` takes "wordle" for Word and misses "SAPta"; the strengthen dialog does not say why it went back; Today does not show an open programme without a date; changed `queries`/`keywords` of a YAML source have no effect after the first start; a second YAML document in a file is ignored; comma-separated CSV in Turkish Excel.

Round 63, fixed (tests: `zz_bughunt_r63a_test.go`, `zz_bughunt_r63b_test.go`, `zz_bughunt_r63c_test.go`, `round63a.spec.ts`, `round63b.spec.ts`):
- R63A-1 `program_tracking.seen_at` (migration 1280): a page that offers to apply today is open, also a year after the first time.
- R63A-2 `StillFits` keeps another degree of the same field.
- R63A-3/4 wizard: a test result belongs to the values tried; "Continue" stores the provider and then reads the pasted CV.
- R63A-5 `ParseClassYears`: a preference in the clause of "tercihen" only narrows the group.
- R63A-6 `showsAnother`: a posting beside a hidden wall, and one stored before, are accepted.
- R63A-7 no withdrawn country codes. R63A-8 a quoted fee warning without a full stop; long fee lists are cut at 20 items.
- R63B-1/2 `AnswersOf`, `Grounds`: the model's question supports no figure or tool; tools are matched as words and shown in the review.
- R63B-3 `moveDeadline`: the deadline of an online copy's posting goes to a kept job without one, and back on undo.
- R63B-4 `takeStarBack` leaves a job with notes, a next step, a contact or an application on the tracker.
- R63B-5 a strengthened bullet is offered and stored only for the text it was written from.
- R63B-6 English notes of the shipped sources and programmes (`note_en`, `notes_en`).
- R63B-7 digest: English plurals; `ShortDate`.
- Open, low: "İngiltere / İskoçya" as one wanted place excludes London; "BAE", "Çek Cumhuriyeti", "Bosna", "Kongo" are not known as countries; Turkish file names in the English UI; saved to interview without applied gives "Responses: 0 (interviews 1)"; "23:59" at date-only deadlines; raw library text in import errors; work done between "ready to import" and quitting is in no backup; a deadline a copy gets after the merge does not reach the kept job; the strengthen dialog keeps its language after a switch.

Round 62, fixed (tests: `zz_bughunt_r62a_test.go`, `zz_bughunt_r62b_test.go`, `zz_bughunt_r62c_test.go`, `round62a.spec.ts`, `round62b.spec.ts`):
- R62A-1 `ParseClassYears`: years or "all" named after a "tercihen" clause, or beside a dropped "hariç" clause, exclude nobody.
- R62A-2 `PartsOf`/`InPart`: several parts, "(hibrit)", and further cities in the location text; the same rule in filter, SQL and insights.
- R62A-3 wizard: "Continue" stores a provider that was tested or typed; "Skip" does not.
- R62A-4 `MergeJobs` refuses when the duplicate has notes on its own.
- R62A-5 another posting at a direct address becomes a job of its own; a known wall or a job in use still tells.
- R62A-6 `EmployerKey`: the user's own (declarative) feeds do not hide the employer.
- R62A-7 `CountryNamed` knows all countries in Turkish and English.
- R62A-8 a fee sentence inside quotes is read to its end.
- R62B-1 `StillFits`: a CV review left open neither overwrites what was typed since, nor adds an entry twice, nor fails on a deleted one.
- R62B-2 `LabelEdit.Missing`: a translation written since the proposal stays.
- R62B-3 the autopilot switch stores only itself.
- R62B-4/5 `SeenOpen`: last season's "open" is not shown as open; a page that opened early sends no lead reminder and Today says it is open.
- R62B-6 "(tahmini)" in the calendar title of estimated dates.
- R62B-7 dates stored for a wrong year can be deleted.
- R62B-8 the year in a posting's title does not break the link to its programme; "Başlangıç: {date}".
- Open, low: "İskoçya" wanted and a small town stored without a country is excluded; "Kendi telefonuyla günlük 1.500 TL kazanç" is flagged; the import does not name the changes it left out.

Round 61, fixed (tests: `zz_bughunt_r61{,a,b}_test.go`, `round61{a,b}.spec.ts`):
- R61A-1 class years: all that follows "tercihen" is dropped, not only its part; years beside a group left out still count.
- R61A-2/8 on a big job site only a page with JSON-LD replaces a new job; a title is the site's name only when it equals a label of the host.
- R61A-3 a second "s" is decided by what the first one really stored.
- R61A-4 parts of a country have their Turkish names and "Scotland, UK" (`PartOf`, `InPart`); their cities count in that country only; the inbox filter has a `part:` token.
- R61A-5 a posting added by hand is never closed for its age.
- R61A-6 "if you want this job, pay" and "telefonunla günlük ..." are flagged; more ways to quote a demand are not.
- R61A-7 the undo of a merge compares with the text given then (migration 1270). Also: a far deadline of the kept job no longer hides that of a copy; `OwnAddress` for writing back.
- R61B-1 a country may be written out; an unknown code is refused by `Validate` and counts as unset in the filters.
- R61B-2/7 "Test connection" stores nothing (`TryProvider`); the stored key goes to no other server.
- R61B-3 deleting a provider or its key asks first.
- R61B-4 a posting whose source hides the employer has its own card and notes (`EmployerKey`, "job:<id>"); the old shared note is shown, not sent.
- R61B-5 the preference scope of the reports knows every place of a posting.
- R61B-6/8 licence dates of different precision; a deleted embedding provider no longer blocks saving. Also: a bullet without text but with tools or evidence is an error instead of being dropped.
Seen, open (low): "Eğitim ücreti işe başlarken eğitmene ödenir" is not flagged; an undo may bring back a field value older than one the AI read meanwhile; a profile error on screen keeps its language after a switch.

Round 60, fixed (tests: `zz_bughunt_r60{,a,b}_test.go`):
- R60A-1/2 `showsAnother`: a posting replaces the login wall sent first; a wall titled with the site's name no longer replaces a saved job (`noPosting`, `sameTitle`, `withoutSite`).
- R60A-3/4 only the part of a bracket about the certificate is dropped; a part with "hariç" stays when it says who may apply; years that are only preferred exclude nobody.
- R60A-5 a wanted part of a country (`countryParts`) knows its larger cities and those elsewhere; any other city there is unknown.
- R60A-6 an exclusion in doubt is settled after a refresh and by `MatchService.Status`; until then it counts as stale. A score that arrives meanwhile wins (`KeepExclusion`).
- R60A-7 warnings that quote the demand and ordinary jobs with a telephone are not suspicious.
- R60A-8 a new learning plan replaces only the plan of its own skill.
- R60B-1/3 the autopilot remembers a shown notice when the disk is full, and announces nothing "Bugün" does not show.
- R60B-2 the deadline no longer excludes a job the user has applied to: its score stays.
- R60B-4/5 a reminder counts calendar days, and minutes below 45. R60B-6 "closing soon" includes day 14.
Seen, open (low): the weekly digest can list one job under responses twice; its "Upcoming" can hold a step of earlier the same day; a posting stored under "...#:title" becomes one more job when its title gets an addition; in the inbox place filter an unlisted Scottish city without "Scotland" is missing.

Round 59, fixed (tests: `zz_bughunt_r59{a,b,c}_test.go`, `round59{a,b,c}.spec.ts`):
- R59A-1 (high, from round 58) an excluded job lost its mark on any small change: `rejudge` now only puts it in doubt (`match_profile = ''`) and `match.Recheck` decides, locally.
- R59A-2/3 a fee demand or daily money from home beside a warning, or said as a noun, is flagged again.
- R59A-4/5 class years beside "(hazırlık hariç)" and a language beside "(sertifika gerekmez)" are read again.
- R59A-6 a misread level is corrected also when the employment type is known.
- R59A-7 Scotland, Wales, Northern Ireland and KKTC are not a whole country; "England"/"İngiltere" stays the UK.
- R59A-8 a rewritten posting no longer says "Profile changed" (`Job.matchRewritten`).
- R59C-1 (high) a saved job added by hand was overwritten by what its address showed later (login wall, next posting): `showsAnother`.
- R59C-2 empty or incomplete answers stay in the cache but are not used again (`Task.Keep`).
- R59C-3 a 403 of OpenRouter's moderation is the fault of one posting. R59C-8 `4.0` is an integer.
- R59C-4 a learning plan follows the alias of its skill. R59C-5/6 "C/C++" and "ileri düzey Excel" are matched with the profile.
- R59C-7 the toast says "already in the pool" for a posting sent twice.
- R59B-1 a merged job is as fresh as its newest copy that is online (`freshPosted`, `freshDeadline`).
- R59B-2 state changes of one job are stored one after the other. R59B-7 a job found by a search stays open when the search is cleared.
- R59B-3/4 a merge moves the user's corrections and the only text to the kept job, and the undo gives them back (`merge_fields.go`, migration 1260).
- R59B-5 a job kept open by another posting leads to that one (`liveAddress`).
- R59B-6 a posting added by the extension or by address is checked at once. R59B-8 a hidden copy is no duplicate.
Seen, open (low): "at a trial laboratory" is not an offer text for `onTrial`; "B sınıfı ehliyet (fiilen ...)" in `reOtherLicence`; wanted "Almanya" and a small town without a country is left out by the inbox place filter; extraction has 90 s also for local models; "Microsoft Word" is not "Word"; shadow DOM text is not sent by the extension.

Round 58, fixed (tests: `zz_bughunt_r58{a,b,c}_test.go`, `round58a.spec.ts`, `round58c.spec.ts`):

- R58A (review of round 57): "a paid trial project" read as an offer; "Motor/İş makinası/Kaptan ehliyeti" proved a car licence; the year filled in by the date picker stayed after the month changed (29 February too); a rejection was lost beside an older application that already had its letter; jobs unticked in the mail dialog came back ticked after Escape; "Machine Learning/Social Work/QA - Recruiter" took the field for the job; Back and Continue in the wizard read an accepted CV again; a reply check of old mailbox settings reported its error against the new ones.
- R58B: a `filtered_out` job was never judged again after its reason was gone (`store.rejudge`, migration 1250 does it once for all); a wanted place that is a whole country excluded all jobs there (`contract.WholeCountry`); "Sistem Yöneticisi", "Phase II", "IV Therapy", "Senior Living", "Teaching Fellow" read as a level (stored titles are read again); fraud warnings, daily pay, covered fees and "pasif gelir fonları" flagged suspicious; "1. sınıf hariç", "en fazla 3. sınıf", "yüksek lisans öğrencileri de"; a score is stale when the employer rewrites the text (more than three words, same source); "gerekmez", "aranmamaktadır", "No German required", "desired"; statistics left out nationwide jobs.
- R58C: a fact deleted from the profile was still given to the letter, answers and LinkedIn prompts; rebuilding the CV cleared "profile changed" while answers kept the old pay and notice period; a student's notice period was ignored; a summary in another language than the CV was not told; certificates and projects without bullets had no way onto the CV (boxes in the CV tab, `SetItem`); the plain-text CV kept an old phone number; a start date of a year alone never passed; `%C5%9F` in a printed link.
- Left: a posting that names only a district ("Kadıköy") is excluded for an İstanbul user (see MT-30); "This is no scam: pay the registration fee today." is not flagged; after the name in the profile is corrected the PDF with the old name stays in the folder; "Application languages" of the profile is used nowhere; a letter the model returns in the wrong language is not detected.
- The old test R16M expected "1. sınıf hariç …" to mean year 1; it now expects "unknown".

Round 57, fixed (tests: `zz_bughunt_r57a_test.go`, `round57a-d.spec.ts`):
- Rules of round 56: a rejection letter more than a day after the application was closed by hand waited for, and rejected, the next application (high; for a rejection jobs closed in the last 90 days count); ordinary licence names no longer proved "Ehliyet" (back to a deny list, `reOtherLicence`); "a risk assessment company" was a try-out (`trialGroup`); "Paramedic - Recruiter" was HR (`namesJob`: only a department or employer name gives way); "Semi-monthly pay: $28.50 per hour"; "Entry level 3 - 15 USD"; `[0, 0, text]`; focus after a deletion; a job chosen during a reload.
- Lost work: a note typed until the app quits (autosave after 0.8 s in `TrackingBox`, saves run one after the other, fields are not reloaded after an own save); profile.yaml changed elsewhere while the form was dirty was overwritten (asks first); jobs of a mailbox check on Escape (Cancel still drops them); a date without a year beside "Saved" (the next such day, `fillYear`); interview answers cut at 4,000; a pasted CV passed over by Continue.
- Told now: a failing hourly reply check (`replyCheckError`) and automatic backup (`AutoBackupInfo.error`), both kept in memory only.
- UI: a click on a checkbox scrolled the whole app out of the window (high; the hidden input needs a positioned label); Tab after a button that disabled itself; the wizard's refusal out of sight; faded rows below 4.5:1; late answer closes the reopened name dialog; Escape over the wizard (the wizard is first in the page now).
- Open (seen, no test): after deleting a saved view by keyboard the focus is on the body; date on the highlighted row of the company page 3.75:1, "changes" badge of the CV review 4.14:1, added text of the CV comparison 3.59:1; "Queued" message keeps the old language after a switch; unsaved profile edits at quit are not asked about; an `AddCandidates` error after the dialog closed is dropped; `DateSelect` of programmes and of the field editor without a year stays empty.

Round 56, fixed (tests: `zz_bughunt_r56*_test.go`, `round56c.spec.ts`, `round54c.spec.ts`):
- Rules of round 55: "our trial lesson on Monday" was an offer again (high; "our trial X" is the job only before a group noun, `reTrialGroup`); an application closed long ago kept an invitation from waiting (`EmployerTargets` counts open ones and those closed since the mail); excavator, drone and A2 licences proved "Ehliyet" (`isRoadLicence` takes whole names only); "Healthcare - Recruiter"; `max: 0`; "Entry level 5 - 10 USD"; semi-monthly pay in other word orders; "Fluent English" and 24 more languages; a plan stored under the older key of its skill.
- Schedule: the retry one hour after an offline refresh was lost behind the Youthall pass and at the first start (`Scheduler.Retry`); a last run in the future is due at once (the older test expected a whole interval, changed on purpose); quitting was stored as a Youthall error; 503 then one 404 gave a page up; "opens soon" twice with a lead over 60 days; daily backup skipped days (30 min slack); "Track" notified in quiet hours.
- Inbox: 200 newer jobs pushed the open job out of the list and opened another one (high, `useJobs` reads on until it has the open job, at most 2,000 rows).
- UI: the app font draws the lira sign like a pound sign (one glyph of Inter, `assets/fonts/lira.woff2`); deleting a programme asks; focus after closing or tracking a programme; `aria-activedescendant` in the job list and the palette; headers wrap at 200 % zoom; counts with separators.
- Open: a running app keeps the time zone it started with; a failed `ApplyPending`, automatic backup or reply check is only logged; the interview answer field cuts a paste at 4,000 characters without a word (read only, not tested). A CGO build that fails leaves the old `bin/e2e/vardiya`: always export CGO_ENABLED=0 before `e2e:build`.

Round 55, fixed (tests: `zz_bughunt_r55*_test.go`, `round55c.spec.ts`):
- Rules of round 54: a waiting rejection fell on another application of the same employer (high, `takeResponse`: once a job of the employer is known, only a mail that names its job waits); a posting that always fails was sent without end when alone (`maxFreeFailures`, then the daily limit counts); "our trial preparation team" was no offer; "transporting pets from home to vet" flagged; "Software Engineer, Recruiter" was HR; "Entry level 2 - 12.08"; a restore stopped half way cut the Dropbox link when repeated; waiting mails outlived the removed password.
- Profile skills called missing: languages, certificates, a driving licence in general words or with several classes; "becerileri". The learning plan follows the app language. A skill with a cleared name was deleted on save, now an error.
- Sources: a passed deadline is read again (Kariyer.net, SecretCV) and dropped when the board took it off; unusable SecretCV category pages ended as success; errors in the language of the interface; `salary: [min, max]` is a range; "semi-month" and "one-time" pay is no monthly pay.
- The buttons of a package follow its badge (`shownStatus`), also when the job was marked in the tracker.
- Settings: last automatic backup and the update result are read again when the screen opens.
- Open: SmartRecruiters boards above 300 postings (Bosch: 4009) cannot be added; the error now says so, a country choice in the dialog is missing. A check stopped between recording a mail and storing it as waiting loses the waiting. A backup made within 24 h may hold a waiting mail.

Round 54, fixed (tests: `zz_bughunt_r54*_test.go`, `round54c.spec.ts`):
- Rules of round 53: "for a paid trial with our head chef" became an offer (high, `onTrial`); an outage inside a batch dropped the other postings for good (high, `givenUp` needs a new answer per failure); lures "taking surveys from home", "get rich investing"; "Entry level 12 - 15.50"; HN pay as "120-150k EUR"; a recruiter behind a hyphen.
- A removed waiting company dropped the others that waited; a failed or stopped search for the target roles counted as done (`Collector.Fetched`).
- Clip: one LinkedIn/Indeed posting under two addresses became two jobs (`postingAddress`, `vjk`).
- E-mail: more than 200 jobs could not be added; no-break spaces in an app password; a page without data overwrote the mail; an answer read before the job was marked as applied was lost (`retryWaiting`, 24 h); hotmail.co.uk as an employer; a Turkish sentence in English postings.
- Today and digest listed jobs whose deadline has passed; 00:00 in the digest; follow-ups named the milestone instead of the days, came for applications of any age and beside a step planned for today.
- Applications: the badge contradicted the tracker (`shownStatus`). A restore cut a linked profile or applications folder (`putBack`).
- Open, low: "driving licence ... sales role" is not answered from the bank (`not` words of QDrivingLicence); 6,000 excluded unscored jobs cost Today 0.55 s.

Round 53, fixed (tests: `zz_bughunt_r53*_test.go`, `round53c.spec.ts`):
- Rules of round 52 (8, one high): trial phrases in replies, driving licence answers, grade next to pay, "get rich"/homeward phrases, recruiter as a head word, HN titles; the city of a job is always searchable (`indexedPlace`, migration 1249).
- Autopilot: a posting whose reading always fails at the provider was sent without end (`givenUp`); a failing extraction provider paused scoring and hid behind it, Stop was undone by an answer (`pauses` per class, `stoppedUntil`).
- Matching: postings without a text took places of the top N; 500 excluded newer postings hid suitable older ones (`maxUnscoredRead`).
- Providers: an empty answer cut by a content filter was retried as an outage; embedding calls were missing in the usage log (`OnEmbed`).
- Onboarding: job sites were never searched for the target roles entered in the wizard (high, `profileChangedQueries`); a provider connected during the collecting never led to scoring.
- Sources: a company added during a run was never fetched (`waiting`), and errors of actions were wiped by the next reload; a stopped run reported failed sources; a shipped board the user had added was fetched twice.
- Programmes: a master's year was compared with bachelor class years; the page of a listed programme became a second one.
- Test only: round50 "6 moving or deleting" read the focus one frame too early.

Round 52, fixed (tests: `zz_bughunt_r52*_test.go`, `round52b.spec.ts`, `round52c.spec.ts`):
- Rules of round 51: an offer "at our Dayton plant" was no offer (high); "Entry level 18 - 25 USD" lost its low end; footers of a posting with two links; HN titles with pay; "Get rich working from home"; "from home to dialysis"; numbers in the name of a skill; "Civil Engineer / Lecturer".
- Undoing one merge of a chain wrote the deadline of another posting; a deadline of a copy that is still merged was dropped.
- Inbox: a double click on Hide hid two jobs; a corrected city was not shown, not searchable and not told to the model (`Job.Place`, `indexedPlace`, migration 1248); "E sınıfı" searched for every word with e; a typed "istanbul" was a second city; "Fits me" left an invisible role filter; names of ticked employers without jobs; order of ticks in saved views.
- Applications: answers of the bank to another question; the note was lost when the letter failed; an edit that could not be saved on leaving was lost without a word; pay and military status in the other language; translated names as errors in the CV of the other language; a saved plan was deleted or replaced without a question; keyboard focus.

Round 51, fixed (tests: `zz_bughunt_r51*_test.go`):
- Rules of round 50: "join our team as a nurse for a trial shift" became an offer (high); "A2 sınıfı" proved a car licence (high); "Band 5 - 15.50 GBP" as a range; "working from home to support your family" no lure, "rich support" one; site footers inside `<main>`; ordinals of a year of study; "Civil Engineer, Hospital Projects" as healthcare.
- Undoing a merge gives back exactly what it changed (`job_merges.star_row`, `star_to`, `old_deadline`); a deadline from the tracking box filters a job that has a score.
- HN: roles outside technology were lost or replaced by pay, funding stage or address; "full-time or part-time" was part-time; "No remote" in YAML sources was remote; a control character or a byte order mark cost the whole feed.
- CV: file names of names like "Zoë", "Łukasz", "Əli"; "-18 °C" lost its minus; characters drawn as boxes (`typst.FontGlyphs`, made by rendering: 25 characters are in a cmap and still become boxes).
- Start: a full or locked disk ended the app in three places (company list, programmes, pipeline); tried with the real binary on a locked database. Daily update check (20 h), typst of an older app version, scores in the CSV, numbers in the fact hint of a plan, stale plans after an edit of profile.yaml.
- Open: a database of a newer app is opened without a word, and its own backups are then refused. `log.Fatalf` before the window exists is seen by nobody; a refusal needs a dialog tried on the three desktops first.
- Open, low: RSS deadline at midnight with a weekday; `<media:title>` joined to the title; an export name typed without its extension may replace a file.

## Residual risks (by design, kabul edildi)
- DNS rebinding: 2026-12-24'te dial-time guard geldi (internal/webfetch/transport.go dialGuard + PublicTransport; validator ile aynı publicIP helper'ı; doğrulanan IP literal dial edilir). Wiring: yalnız pageClient (main.go, collect.PoliteClient.SetTransport). AÇIK residual: collector'un default client'ı (collect.go:111 ATS board fetch) ve cmd/fetchcheck + cmd/extractcheck dev tool'ları guard'sız; multicast/rezerve aralıklar (224/4, ff00::/8) publicIP tarafından açıkça reddedilmiyor (validator semantiğiyle aynı).
- Hex IP formları (0x7f000001) yakalanmıyor; decimal/octal covered.
- Redirect policy yalnız SetRedirectPolicy implement eden Doer'lar için geçerli.
- PT-4 collateral: Identity-H cmap fontlarda genuinely undecodable glif post-TJ phantom'dan ayırt edilemez ve onunla birlikte düşer (eski davranışla aynı); single-byte fontlar artık doğru yüzeyler.
- Pre-existing (bu turdan bağımsız): `go build ./...` root package ve build/ios için "function main is undeclared" hatası veriyor (Wails build-tag yapısı) — CI build invocation'ını kontrol etmek gerekebilir.
