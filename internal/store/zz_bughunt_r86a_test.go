package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r86job(src model.ATS, slug, id, key, pay string) model.Job {
	j := model.Job{CanonicalKey: key, Source: src, SourceID: id, URL: "https://x/" + id, Title: "Nurse", Company: "Acme", CompanySlug: slug, SalaryText: pay,
		DescriptionText: "We look for a nurse.",
		Postings:        []model.Posting{{Source: src, SourceID: id, URL: "https://x/" + id}}}
	if pay != "" {
		n := 50000.0
		j.SalaryMin, j.SalaryMax, j.SalaryCurrency, j.SalaryPeriod = &n, &n, "TRY", "month"
	}
	return j
}

// The kept job is on the employer's own board and on a feed; the copy of its pay must stay
// known as a copy when the feed is fetched.
func TestR86ACopiedPayAfterAFeedFetch(t *testing.T) {
	feed := model.ATS("")
	for _, f := range []model.ATS{"remotive", "remoteok", "himalayas", "arbeitnow"} {
		if f.IsFeed() {
			feed = f
			break
		}
	}
	if feed == "" {
		t.Fatal("no feed")
	}
	for _, c := range []struct {
		name, feedPay, after, undone string
		fetch                        bool
	}{
		{"control: no fetch", "", "pay copy", "", false},
		{"feed without pay", "", "pay copy", "", true},
		{"feed with a pay", "pay feed", "pay feed", "pay feed", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := t.Context()
			st, err := Open(":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer st.Close()
			ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{r86job(model.ATSLever, "acme", "k", "k", ""), r86job(model.ATSLever, "acme", "c", "c", "pay copy")})
			if err != nil {
				t.Fatal(err)
			}
			if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-16T11:00:00Z"); err != nil {
				t.Fatal(err)
			}
			if c.fetch {
				if _, _, err := st.UpsertJobs(ctx, "2026-12-17T10:00:00Z", []model.Job{r86job(feed, "feed", "f", "k", c.feedPay)}); err != nil {
					t.Fatal(err)
				}
			}
			j, _ := st.GetJob(ctx, ids[0])
			if j.SalaryText != c.after {
				t.Errorf("after the fetch %q, want %q (src %v)", j.SalaryText, c.after, j.FieldSrc)
			}
			if err := st.UnmergeJob(ctx, ids[1]); err != nil {
				t.Fatal(err)
			}
			if j, _ = st.GetJob(ctx, ids[0]); j.SalaryText != c.undone {
				t.Errorf("after the undo %q, want %q", j.SalaryText, c.undone)
			}
		})
	}
}

// A feed fetched after the employer's board: the pay shown and the amounts behind it belong together.
func TestR86AAmountsAfterAFeedFetch(t *testing.T) {
	for _, c := range []struct {
		name string
		feed float64
		pays string
	}{{"control: no fetch", -1, ""}, {"feed without pay", 0, ""}, {"feed with another pay", 90000, "90000 TRY"}} {
		ctx := t.Context()
		st, err := Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{r86job(model.ATSLever, "acme", "k", "k", "50000 TRY")})
		if err != nil {
			t.Fatal(err)
		}
		if c.feed >= 0 {
			f := r86job("remotive", "feed", "f", "k", c.pays)
			if c.feed > 0 {
				f.SalaryMin, f.SalaryMax = &c.feed, &c.feed
			}
			if _, _, err := st.UpsertJobs(ctx, "2026-12-17T10:00:00Z", []model.Job{f}); err != nil {
				t.Fatal(err)
			}
		}
		j, _ := st.GetJob(ctx, ids[0])
		if j.SalaryText != "50000 TRY" || j.SalaryMin == nil || *j.SalaryMin != 50000 {
			m := -1.0
			if j.SalaryMin != nil {
				m = *j.SalaryMin
			}
			t.Errorf("%s: %q with the amount %v", c.name, j.SalaryText, m)
		}
	}
}

// The kept job had a pay of its own that its new text names no more; the merged copy still names one.
func TestR86AOwnPayGoneCopyHasOne(t *testing.T) {
	for _, own := range []string{"", "60.000 TL"} {
		ctx := t.Context()
		st, err := Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		k := r86job(model.ATSLever, "acme", "k", "k", "")
		k.DescriptionText = "We look for a nurse. " + own + " a month."
		ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{k, r86job(model.ATSLever, "acme", "c", "c", "pay copy")})
		if err != nil {
			t.Fatal(err)
		}
		if own != "" {
			n := 60000.0
			if err := st.ApplyExtraction(ctx, ids[0], Patch{SalaryText: own, SalaryMin: &n, SalaryMax: &n, SalaryCurrency: "TRY"}, "2026-12-16T10:30:00Z"); err != nil {
				t.Fatal(err)
			}
		}
		if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-16T11:00:00Z"); err != nil {
			t.Fatal(err)
		}
		k.DescriptionText = "We look for a nurse. The pay is good."
		if _, _, err := st.UpsertJobs(ctx, "2026-12-17T10:00:00Z", []model.Job{k}); err != nil {
			t.Fatal(err)
		}
		if j, _ := st.GetJob(ctx, ids[0]); j.SalaryText != "pay copy" {
			t.Errorf("own pay %q before: now %q (%v), want that of the copy", own, j.SalaryText, j.FieldSrc)
		}
	}
}
