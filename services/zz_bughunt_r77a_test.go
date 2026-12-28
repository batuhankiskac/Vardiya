package services

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/programs"
	"github.com/batuhankiskac/vardiya/internal/store"
)

const r77aNo = "Maalesef Sorumlu Hemşire pozisyonu için başvurunuz olumsuz sonuçlandı. "

// Round 77, reviewer A. The new reInvitesNow allows only "also like/love" between "would" and
// "to", and a fixed list of words before "invite you". These invitations of today were an
// interview at eba8dbe and at 544c10d; now the application is stored as rejected.
func TestR77AInvitationWithAnAdverb(t *testing.T) {
	const en = r75aNo + "Head Nurse position. "
	r73aMails(t, r74aMail{
		{"would very much like to invite", "Nurse", en + "We would very much like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"would however like to invite", "Nurse", en + "We would however like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"would now like to invite", "Nurse", en + "We would now like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"would instead like to invite", "Nurse", en + "We would instead like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"kindly invite", "Nurse", en + "We kindly invite you to an interview for the Nurse position.", model.StateInterview},
		{"warmly invite", "Nurse", en + "We warmly invite you to an interview for the Nurse position.", model.StateInterview},
		// controls
		{"control: would like to invite", "Nurse", en + "We would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: would also like to invite", "Nurse", en + "We would also like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: cordially invite", "Nurse", en + "We cordially invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: we invited you", "Nurse", "Last week we invited you to an interview for the Nurse position. " + r75aNo + "Registered Nurse position.", model.StateRejected},
	})
}

// A present wish beside the invitation of before ("apply again", "offer you feedback") makes
// the refusal an interview. Rejected at eba8dbe.
func TestR77ARefusalWithAWishBesideTheOldInvitation(t *testing.T) {
	const no = r75aNo + "Registered Nurse position."
	r73aMails(t, r74aMail{
		{"love to see you apply again", "Nurse", "We were happy to invite you to an interview for the Nurse position and would love to see you apply again in the future. " + no, model.StateRejected},
		{"like to offer you feedback", "Nurse", no + " We invited you to an interview for the Nurse position and would like to offer you feedback.", model.StateRejected},
		{"if you would like to discuss", "Nurse", no + " We invited you to an interview for the Nurse position, and if you would like to discuss our feedback, please call us.", model.StateRejected},
		{"görüşmek isterseniz", "Hemşire", "Geçen hafta sizi Hemşire pozisyonu için mülakata davet etmiştik, geri bildirim için görüşmek isterseniz bize yazabilirsiniz. " + r77aNo, model.StateRejected},
		// controls
		{"control: would like to thank you", "Nurse", "We invited you to an interview for the Nurse position and would like to thank you for your time. " + no, model.StateRejected},
		{"control: davet etmiştik", "Hemşire", "Geçen hafta sizi Hemşire pozisyonu için mülakata davet etmiştik. " + r77aNo, model.StateRejected},
		{"control: a second interview", "Nurse", r75aNo + "Head Nurse position. We invited you to a first talk last week and would like to invite you to an interview for the Nurse position.", model.StateInterview},
		{"control: görüşmek isteriz", "Hemşire", r77aNo + "Hemşire pozisyonu için sizinle görüşmek isteriz.", model.StateInterview},
	})
}

// R76A-1 is half fixed: these usual invitations are still taken for something of the past.
// Also rejected at eba8dbe, an interview at 544c10d.
func TestR77AInvitationInStillOtherWords(t *testing.T) {
	const en = r75aNo + "Head Nurse position. "
	r73aMails(t, r74aMail{
		{"would you be available", "Nurse", en + "Would you be available for an interview for the Nurse position next week?", model.StateInterview},
		{"please select a time", "Nurse", en + "Please select a time for your interview for the Nurse position.", model.StateInterview},
		{"please use the link", "Nurse", en + "Please use the link below to schedule your interview for the Nurse position.", model.StateInterview},
		{"happy to meet you", "Nurse", en + "We would be happy to meet you for an interview for the Nurse position.", model.StateInterview},
		{"pleased to confirm", "Nurse", en + "We are pleased to confirm your interview for the Nurse position on Monday at 10:00.", model.StateInterview},
		{"karar verilmiştir", "Hemşire", r77aNo + "Hemşire pozisyonu için mülakata davet edilmenize karar verilmiştir.", model.StateInterview},
		// controls
		{"control: please choose a time", "Nurse", en + "Please choose a time for your interview for the Nurse position.", model.StateInterview},
		{"control: another field refused", "Nurse", r75aNo + "Cook position. Would you be available for an interview for the Nurse position next week?", model.StateInterview},
		{"control: davet edilmiştiniz", "Hemşire", "Hemşire pozisyonu için mülakata davet edilmiştiniz. " + r77aNo, model.StateRejected},
	})
}

// The calendar has the stated window to come, though one without a last day goes on.
func TestR77ACalendarHasTheNextStatedWindow(t *testing.T) {
	ctx, now := context.Background(), time.Now()
	day := func(n int) string { return now.AddDate(0, 0, n).Format(programs.DateLayout) }
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	repo := &programs.Repo{DB: st.DB()}
	id, err := repo.Add(ctx, programs.Program{Key: "p", Company: "Globex", Name: "Yaz", Type: programs.TypeSummer, Source: programs.SourceUser}, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []programs.Window{{Year: now.Year() - 1, Open: day(-10)}, {Year: now.Year(), Open: day(60), Close: day(90)}} {
		if err := repo.SetWindow(ctx, id, w); err != nil {
			t.Fatal(err)
		}
	}
	if err := repo.Track(ctx, id, 14, now); err != nil {
		t.Fatal(err)
	}
	events, err := NewTrackerService(st).calendarEvents(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Start.Format(programs.DateLayout))
	}
	if !slices.Equal(got, []string{day(60), day(90)}) {
		t.Errorf("the calendar has %v, want %s and %s", got, day(60), day(90))
	}
}
