package services

import (
	"context"
	"fmt"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

const r38ANo = "Unfortunately, we will not be moving forward with your application."

func r38AApplied(title, company string) string {
	return "Thank you for applying for the " + title + " position at " + company + ". " + r38ANo
}

type r38ACase struct {
	name, subject, text string
	jobs                [][3]string // company, title, state
	want                []string    // states after the mail
}

func r38ARun(t *testing.T, cases []r38ACase) {
	t.Helper()
	for i, c := range cases {
		s, st, _ := newEmailService(t)
		ids := make([]int64, len(c.jobs))
		for k, j := range c.jobs {
			ids[k] = serviceJob(t, st, fmt.Sprintf("e%d", k), j[0], j[1], model.StateNew)
			if j[2] == "new" {
				continue
			}
			for _, state := range []model.UserState{model.StateApplied, model.UserState(j[2])} {
				if err := st.SetUserState(context.Background(), ids[k], state); err != nil {
					t.Fatal(err)
				}
			}
		}
		if sum := r35CScan(t, s, r35CMail("hr@acme.com", "Acme HR", fmt.Sprint(i), c.subject, c.text)); sum.Detected != 1 {
			t.Errorf("%s: %+v", c.name, sum)
		}
		for k, j := range c.jobs {
			if got := string(r35CState(t, st, ids[k])); got != c.want[k] {
				t.Errorf("%s: %s at %s is %s, want %s", c.name, j[1], j[0], got, c.want[k])
			}
		}
	}
}

// Boards add the place, the contract or a code to a title and the mail leaves it
// out: "Senior Nurse" is the job "Senior Nurse (Leeds)", not the job "Nurse".
func TestBughuntR38ATitleWithEnd(t *testing.T) {
	r38ARun(t, []r38ACase{
		{"both open", "Your application", r38AApplied("Senior Software Engineer", "Acme"),
			[][3]string{{"Acme", "Software Engineer", "applied"}, {"Acme", "Senior Software Engineer (Remote)", "applied"}}, []string{"applied", "rejected"}},
		{"run-in title", "Your application", "Thank you for your interest in the Senior Software Engineer position. " + r38ANo,
			[][3]string{{"Acme", "Software Engineer", "applied"}, {"Acme", "Senior Software Engineer (Remote)", "applied"}}, []string{"applied", "rejected"}},
		{"title in the subject", "Your application for Senior Nurse", r38ANo,
			[][3]string{{"Acme", "Nurse", "applied"}, {"Acme", "Senior Nurse - Leeds", "applied"}}, []string{"applied", "rejected"}},
		{"Turkish", "Başvurunuz", "Kıdemli Mühendis pozisyonu için başvurunuz. Maalesef başvurunuz olumsuz değerlendirilmiştir.",
			[][3]string{{"Acme", "Mühendis", "applied"}, {"Acme", "Kıdemli Mühendis - Ankara", "applied"}}, []string{"applied", "rejected"}},
		{"shorter one closed", "Your application", r38AApplied("Marketing Assistant", "Acme"),
			[][3]string{{"Acme", "Assistant", "rejected"}, {"Acme", "Marketing Assistant (m/f/d)", "applied"}}, []string{"rejected", "rejected"}},
		{"shorter one only in the pool", "Your application", r38AApplied("Senior Software Engineer", "Acme"),
			[][3]string{{"Acme", "Software Engineer", "new"}, {"Acme", "Senior Software Engineer Backend", "applied"}}, []string{"new", "rejected"}},
		{"same title in the pool", "Başvurunuz", "Kasiyer pozisyonu için başvurunuz. Maalesef başvurunuz olumsuz değerlendirilmiştir.",
			[][3]string{{"Acme", "Kasiyer", "new"}, {"Acme", "Kasiyer - Kadıköy", "applied"}}, []string{"new", "rejected"}},
		// The other way round.
		{"two towns", "Your application", r38AApplied("Nurse", "Acme"),
			[][3]string{{"Acme", "Nurse - Leeds", "applied"}, {"Acme", "Nurse - York", "applied"}}, []string{"applied", "applied"}},
		{"one of two towns", "Your application", r38AApplied("Nurse - Leeds", "Acme"),
			[][3]string{{"Acme", "Nurse - Leeds", "applied"}, {"Acme", "Nurse - York", "applied"}}, []string{"rejected", "applied"}},
		{"longer title", "Your application", r38AApplied("Nurse", "Acme"),
			[][3]string{{"Acme", "Nurse (m/f/d)", "applied"}, {"Acme", "Nurse Manager", "applied"}}, []string{"rejected", "applied"}},
		{"longer title, the named one in the pool", "Your application", r38AApplied("Nurse", "Acme"),
			[][3]string{{"Acme", "Nurse", "new"}, {"Acme", "Nurse Manager", "applied"}}, []string{"new", "applied"}},
		{"employer first", "Your application", r38AApplied("Cook", "Acme"),
			[][3]string{{"Acme", "Acme - Nurse", "applied"}, {"Acme", "Cook", "applied"}}, []string{"applied", "rejected"}},
	})
}

// One board gives the brand, another the legal name.
func TestBughuntR38ABrandAndLegalName(t *testing.T) {
	r38ARun(t, []r38ACase{
		{"legal form, closed at the brand", "Your application", r38ANo,
			[][3]string{{"Acme", "Sales Associate", "rejected"}, {"Acme A.Ş.", "Sales Manager", "applied"}}, []string{"rejected", "rejected"}},
		{"legal form, two open", "Your application", r38ANo,
			[][3]string{{"Acme", "Sales Associate", "applied"}, {"Acme Ltd", "Sales Manager", "applied"}}, []string{"applied", "applied"}},
		{"longer name with the title", "Your application", r38AApplied("Sales Manager", "Acme"),
			[][3]string{{"Acme", "Sales Associate", "applied"}, {"Acme Mağazacılık Hizmetleri Ticaret A.Ş.", "Sales Manager", "applied"}}, []string{"applied", "rejected"}},
		// A namesake stays one.
		{"title at both", "Your application", r38AApplied("Nurse", "Acme"),
			[][3]string{{"Acme", "Nurse", "applied"}, {"Acme Medical", "Nurse", "applied"}}, []string{"rejected", "applied"}},
		{"third namesake", "Your application", r38AApplied("Cook", "Acme Foods"),
			[][3]string{{"Acme", "Nurse", "applied"}, {"Acme Medical", "Cook", "applied"}}, []string{"applied", "applied"}},
	})
}

// A shop writes in English about the job it posted in Turkish.
func TestBughuntR38ATranslatedSalesTitle(t *testing.T) {
	r38ARun(t, []r38ACase{
		{"Sales Advisor", "Your application", r38AApplied("Sales Advisor", "Acme"), [][3]string{{"Acme", "Satış Danışmanı", "applied"}}, []string{"rejected"}},
		{"Sales Representative", "Your application", r38AApplied("Sales Representative", "Acme"), [][3]string{{"Acme", "Müşteri Temsilcisi", "applied"}}, []string{"rejected"}},
		{"Nurse", "Your application", r38AApplied("Nurse", "Acme"), [][3]string{{"Acme", "Satış Danışmanı", "applied"}}, []string{"applied"}},
		{"Sales Advisor for a cook", "Your application", r38AApplied("Sales Advisor", "Acme"), [][3]string{{"Acme", "Aşçı", "applied"}}, []string{"applied"}},
	})
}
