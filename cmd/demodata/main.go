// Command demodata fills an EMPTY data folder with a fictional job seeker and
// fictional postings, for the frontend tests (frontend/e2e) and the README
// screenshots. It uses no network and switches every automatic fetch off.
//
//	go run ./cmd/demodata -dir <config home>/Vardiya -lang tr
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/startup"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func main() {
	dir := flag.String("dir", "", "data folder to create")
	prof := flag.String("profile", "docs/examples/profile.nurse.yaml", "profile to copy; empty for none")
	lang := flag.String("lang", "tr", "UI language")
	flag.Parse()
	if *dir == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(context.Background(), *dir, *prof, *lang, time.Now()); err != nil {
		log.Fatal(err)
	}
}

type posting struct {
	title, company, city, salary, text string
	kind                               model.EmploymentType
	days                               int // how long ago it was found
	deadline                           int // days from now, 0 = none
	state                              model.UserState
}

const hospital = "Hastanemizin yoğun bakım ünitesinde vardiyalı çalışacak hemşire arıyoruz. "

var postings = []posting{
	{"Yoğun Bakım Hemşiresi", "Örnek Körfez Hastanesi", "İzmir", "", hospital + "Mekanik ventilatör takibi yapabilen, HBYS kullanan, enfeksiyon kontrolü kurallarına hâkim ve hasta bakımı deneyimi olan adaylar. Yeni hemşirelere oryantasyon verilmesi beklenir.", model.EmploymentFullTime, 0, 9, ""},
	{"Sorumlu Hemşire", "Örnek Ege Sağlık Grubu", "İzmir", "55.000 - 65.000 TL", "Dahiliye servisimizin vardiya planını yapacak, ekip yönetecek sorumlu hemşire arıyoruz. Hasta bakımı ve HBYS deneyimi gereklidir.", model.EmploymentFullTime, 1, 5, ""},
	{"Hemşire (Cerrahi Yoğun Bakım)", "Örnek Yaşam Hastanesi", "Manisa", "", hospital + "İlaç uygulama ve enfeksiyon kontrolü konularında deneyim aranır.", model.EmploymentFullTime, 0, 0, ""},
	{"Servis Hemşiresi", "Örnek Tıp Fakültesi Vakfı", "İzmir", "", "Dahiliye servisinde hasta kabulü ve taburculuk eğitimi. HBYS kayıtlarının tutulması.", model.EmploymentFullTime, 2, 3, model.StateSaved},
	{"İş Yeri Hemşiresi", "Örnek Çelik Sanayi", "Manisa", "48.000 TL", "Fabrikamızın sağlık biriminde gündüz çalışacak iş yeri hemşiresi. İlk yardım ve kayıt tutma.", model.EmploymentFullTime, 3, 0, model.StateApplied},
	{"Acil Tıp Teknisyeni", "Örnek Ambulans", "İzmir", "", "Hasta nakli ve ilk müdahale. B sınıfı sürücü belgesi olan adaylar.", model.EmploymentFullTime, 1, 0, ""},
	{"Fizyoterapist", "Örnek Denge Merkezi", "Ankara", "", "Ortopedik rehabilitasyon seansları planlanması ve uygulanması.", model.EmploymentFullTime, 2, 0, ""},
	{"Muhasebe Uzmanı", "Örnek Lojistik", "İstanbul", "50.000 TL", "Genel muhasebe, e-fatura ve beyanname süreçleri. Logo bilen adaylar.", model.EmploymentFullTime, 1, 12, ""},
	{"Satış Danışmanı", "Örnek Mağazacılık", "İzmir", "", "Mağaza içi satış, kasa ve stok düzeni. Hafta sonu çalışabilecek adaylar.", model.EmploymentPartTime, 0, 0, ""},
	{"Depo Operasyon Görevlisi", "Örnek Dağıtım", "Kocaeli", "", "Mal kabul, el terminaliyle toplama ve sevkiyat hazırlığı.", model.EmploymentFullTime, 4, 0, ""},
	{"Okul Öncesi Öğretmeni", "Örnek Koleji", "Bursa", "", "Dört yaş grubunun günlük programının hazırlanması ve velilerle iletişim.", model.EmploymentFullTime, 5, 20, ""},
	{"Grafik Tasarımcı", "Örnek Ajans", "İstanbul", "", "Sosyal medya ve basılı işler için tasarım. Uzaktan çalışma mümkündür.", model.EmploymentFullTime, 2, 0, ""},
	{"Stajyer Yazılım Geliştirici", "Örnek Yazılım", "Ankara", "", "Go ve React ile geliştirilen ürünlerimizde uzun dönem staj.", model.EmploymentInternship, 1, 15, ""},
}

func run(ctx context.Context, dir, profilePath, lang string, now time.Time) error {
	db := filepath.Join(dir, "vardiya.db")
	for _, f := range []string{db, filepath.Join(dir, profile.FileName)} {
		if _, err := os.Stat(f); !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("%s exists; demo data goes into an empty folder only", f)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if profilePath != "" {
		b, err := os.ReadFile(profilePath)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, profile.FileName), b, 0o600); err != nil {
			return err
		}
	}
	st, err := store.Open(db)
	if err != nil {
		return err
	}
	defer st.Close()
	for i, p := range postings {
		seen := now.Add(-time.Duration(p.days)*24*time.Hour - time.Duration(i)*time.Minute)
		url := fmt.Sprintf("https://ilan.example.com/%d", 1000+i)
		raw := sources.RawJob{SourceID: url, URL: url, ApplyURL: url, Title: p.title, LocationText: p.city, CityHint: p.city, CountryHint: "TR",
			RemoteHint: model.RemoteOnsite, EmploymentHint: p.kind, DescriptionHTML: "<p>" + p.text + "</p>", PostedAt: model.FormatTime(seen), SalaryText: p.salary}
		if p.deadline > 0 {
			raw.DeadlineAt = model.FormatTime(now.Add(time.Duration(p.deadline) * 24 * time.Hour))
		}
		job := collect.Normalize(model.Company{Slug: fmt.Sprintf("demo-%d", i), Name: p.company, ATS: model.ATSManual}, raw)
		ids, _, err := st.UpsertJobs(ctx, model.FormatTime(seen), []model.Job{job})
		if err != nil {
			return err
		}
		if p.state != "" {
			if err := st.SetUserState(ctx, ids[0], p.state); err != nil {
				return err
			}
		}
	}
	if _, err := startup.BackfillRoleCategories(ctx, st); err != nil {
		return err
	}
	for k, v := range map[string]string{
		"onboarding.done":            "1",
		"ui.language":                lang,
		"sources.last_full_fetch":    model.FormatTime(now), // no first-launch fetch
		"sources.auto_refresh_hours": "0",
	} {
		if err := st.SetSetting(ctx, k, v); err != nil {
			return err
		}
	}
	return nil
}
