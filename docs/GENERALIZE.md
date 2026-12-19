# v0.8: Vardiya for every job seeker — shared contract

Vardiya is being open-sourced for anyone looking for any kind of job in Turkey (nurse, accountant,
teacher, sales, warehouse, driver, designer, lawyer, mid-career, senior, career changer), not only
software students. UI stays Turkish-first. This file is the contract every v0.8 change follows.

## Principles
- **Neutral by default, student/tech as modes.** Nothing assumes software, a degree in progress, an
  internship or one specific user. Student-only behaviour (Programs, class-year/GPA/graduation filters,
  internship length, "zorunlu staj") switches on only when `profile.StudentMode(now)` is true.
  Tech-only behaviour (tech lexicon, tech sources/keywords) is a "Teknoloji" pack, on when the profile's
  role categories include a `roles.Technical` category.
- **Unknown never excludes** (unchanged).
- **No fabrication** (unchanged): generated text only selects and rephrases profile facts.
- Every old profile and database keeps working (migrations, aliases).

## Contract (already on main)
- `internal/roles`: `All` is the profession-neutral list: software, data, devops-cloud, security,
  hardware-embedded, product-design, engineering, healthcare, education, finance-accounting,
  sales-marketing, hr-admin, customer-service, legal, operations-logistics, manufacturing-trades,
  hospitality-retail, media-creative, public-social, other. `business` is legacy (not in `All`), must
  be migrated. `Technical` = the "Teknoloji" group.
- `internal/profile`:
  - `Basics.Country` (ISO-2, empty = "TR"), `Basics.Summary`, `Basics.MilitaryStatus`.
  - `Profile.Licences []Licence{ID ("lic.*"), Name, NameEN, Class, Issuer, Date, Expires}`.
  - `Experience.Type` adds apprenticeship | seasonal | self_employed.
  - `Preferences.CareerStage` (student | new_grad | experienced | career_change | "" = derive),
    `Preferences.SeniorityLevels` (subset of `profile.SeniorityLevels`: intern junior mid senior lead
    manager director), `SalaryExpectation`, `NoticePeriod`, `WillingToRelocate`, `WillingToTravel`,
    `ShiftWorkOK`.
  - `(*Profile).Stage(now)`, `StudentMode(now)`, `WantedSeniority(now)` in `internal/profile/stage.go`.

## Turkish labels (UI)
| slug | label |
|---|---|
| software | Yazılım |
| data | Veri ve yapay zekâ |
| devops-cloud | BT altyapı ve bulut |
| security | Siber güvenlik |
| hardware-embedded | Donanım ve gömülü |
| product-design | Ürün ve tasarım |
| engineering | Mühendislik |
| healthcare | Sağlık |
| education | Eğitim |
| finance-accounting | Finans ve muhasebe |
| sales-marketing | Satış ve pazarlama |
| hr-admin | İK ve idari işler |
| customer-service | Müşteri hizmetleri |
| legal | Hukuk |
| operations-logistics | Operasyon ve lojistik |
| manufacturing-trades | Üretim ve teknik işler |
| hospitality-retail | Perakende, otel ve turizm |
| media-creative | Medya ve sanat |
| public-social | Kamu ve sosyal hizmet |
| other | Diğer |

Career stage labels: student = Öğrenciyim, new_grad = Yeni mezunum, experienced = Deneyimliyim,
career_change = Kariyer değiştiriyorum. Seniority labels: intern Stajyer, junior Başlangıç (junior),
mid Orta düzey, senior Kıdemli, lead Takım lideri, manager Yönetici, director Direktör.
