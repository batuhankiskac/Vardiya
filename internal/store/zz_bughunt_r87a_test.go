package store

import (
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r87pay(src model.ATS, id, key, text string, n float64, net *bool) model.Job {
	j := r86job(src, "s"+string(src), id, key, "")
	j.SalaryText = text
	if n > 0 {
		j.SalaryMin, j.SalaryMax, j.SalaryCurrency, j.SalaryPeriod, j.SalaryNet = &n, &n, "TRY", "month", net
	}
	return j
}

func r87show(j model.Job) string {
	s := j.SalaryText
	if j.SalaryMin != nil {
		s += fmt.Sprintf(" =%v", *j.SalaryMin)
	}
	if j.SalaryNet != nil {
		s += fmt.Sprintf(" net=%v", *j.SalaryNet)
	}
	return s + " " + j.FieldSrc["salary_text"]
}

func TestR87APay(t *testing.T) {
	yes := true
	L, F, G := model.ATSLever, model.ATS("remotive"), model.ATS("remoteok")
	for _, c := range []struct {
		name string
		seq  []model.Job
		want string
	}{
		{"control", []model.Job{r87pay(L, "k", "k", "50 net", 50, &yes), r87pay(F, "f", "k", "90", 90, nil)}, "50 net =50 net=true "},
		{"words without amounts", []model.Job{r87pay(L, "k", "k", "good pay", 0, nil), r87pay(F, "f", "k", "90", 90, nil)}, "good pay "},
		{"employer again", []model.Job{r87pay(L, "k", "k", "50 net", 50, &yes), r87pay(F, "f", "k", "90", 90, nil), r87pay(L, "k", "k", "55", 55, nil)}, "55 =55 "},
		{"two feeds, own silent", []model.Job{r87pay(L, "k", "k", "", 0, nil), r87pay(F, "f", "k", "90", 90, nil), r87pay(G, "g", "k", "95 net", 95, &yes)}, "90 =90 "},
		{"feed corrects its pay, own silent", []model.Job{r87pay(L, "k", "k", "", 0, nil), r87pay(F, "f", "k", "90", 90, nil), r87pay(F, "f", "k", "60", 60, nil)}, "60 =60 "},
		{"feed alone corrects its pay", []model.Job{r87pay(F, "f", "k", "90", 90, nil), r87pay(F, "f", "k", "60", 60, nil)}, "60 =60 "},
	} {
		ctx := t.Context()
		st, err := Open(":memory:")
		if err != nil {
			t.Fatal(err)
		}
		defer st.Close()
		var id int64
		for i, j := range c.seq {
			ids, _, err := st.UpsertJobs(ctx, fmt.Sprintf("2026-12-%dT10:00:00Z", 10+i), []model.Job{j})
			if err != nil {
				t.Fatal(err)
			}
			id = ids[0]
		}
		j, _ := st.GetJob(ctx, id)
		if got := r87show(j); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// A new job whose pay the AI read is retitled; the merged copy has a pay.
func TestR87ARetitleThenCopy(t *testing.T) {
	ctx := t.Context()
	st, _ := Open(":memory:")
	defer st.Close()
	mk := func(key, title, text string) model.Job {
		k := r86job(model.ATSLever, "acme", "k", key, "")
		k.Title, k.DescriptionText = title, text
		return k
	}
	ids, _, err := st.UpsertJobs(ctx, "2026-12-10T10:00:00Z", []model.Job{mk("acme|nurse|izmir", "Nurse", "Pay 60.000 TL"), r86job(model.ATSLever, "acme", "c", "c", "pay copy")})
	if err != nil {
		t.Fatal(err)
	}
	n := 60000.0
	if err := st.ApplyExtraction(ctx, ids[0], Patch{SalaryText: "60.000 TL", SalaryMin: &n, SalaryMax: &n, SalaryCurrency: "TRY"}, "2026-12-10T11:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if err := st.MergeJobs(ctx, ids[1], ids[0], "2026-12-10T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.UpsertJobs(ctx, "2026-12-11T10:00:00Z", []model.Job{mk("acme|cook|izmir", "Cook", "Pay 70.000 TL")}); err != nil {
		t.Fatal(err)
	}
	j, _ := st.GetJob(ctx, ids[0])
	t.Log(j.Title, r87show(j))
	n2 := 70000.0
	_ = st.ApplyExtraction(ctx, ids[0], Patch{SalaryText: "70.000 TL", SalaryMin: &n2, SalaryMax: &n2, SalaryCurrency: "TRY"}, "2026-12-11T11:00:00Z")
	_ = st.UnmergeJob(ctx, ids[1])
	j, _ = st.GetJob(ctx, ids[0])
	if got := r87show(j); got != "70.000 TL =70000 llm" {
		t.Error(got)
	}
}

// Three merged copies share one mark; they leave in every order.
func TestR87AMarks(t *testing.T) {
	for _, order := range [][]int{{1, 2, 3}, {3, 2, 1}, {2, 1, 3}, {2, 3, 1}} {
		ctx := t.Context()
		st, _ := Open(":memory:")
		defer st.Close()
		var js []model.Job
		for i := range 4 {
			js = append(js, r86job(model.ATSLever, "acme", fmt.Sprint("k", i), fmt.Sprint("k", i), ""))
		}
		ids, _, err := st.UpsertJobs(ctx, "2026-12-16T10:00:00Z", js)
		if err != nil {
			t.Fatal(err)
		}
		for i := 1; i < 4; i++ {
			_, _ = st.db.Exec(`INSERT INTO notified(key, at) VALUES (?, 'x')`, fmt.Sprintf("remind:deadline:%d:2027-01-05", ids[i]))
		}
		// 1 into 2, 3 into 0, 2 into 0
		for _, m := range [][2]int{{1, 2}, {3, 0}, {2, 0}} {
			if err := st.MergeJobs(ctx, ids[m[0]], ids[m[1]], "2026-12-16T11:00:00Z"); err != nil {
				t.Fatal(err)
			}
		}
		for n, i := range order {
			if err := st.UnmergeJob(ctx, ids[i]); err != nil {
				t.Fatal(err)
			}
			var has int
			_ = st.db.QueryRow(`SELECT COUNT(*) FROM notified WHERE key = ?`, fmt.Sprintf("remind:deadline:%d:2027-01-05", ids[0])).Scan(&has)
			if (has == 1) != (n < 2) {
				t.Errorf("order %v after %d: mark %d", order, n+1, has)
			}
		}
	}
}
