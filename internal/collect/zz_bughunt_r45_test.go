package collect

import (
	"github.com/batuhankiskac/vardiya/internal/model"
	"testing"
)

func TestR45EmploymentTitles(t *testing.T) {
	for _, c := range [][2]string{
		{"Avukat (Stajını Tamamlamış)", "full_time"}, {"Marketing Co-op", "internship"}, {"Barista (Full Time / Part Time)", "full_time"}, // controls
		{"Zorunlu Stajını Yapacak Öğrenci", "internship"}, {"Stajını Yapmak İsteyen Muhasebe Öğrencisi", "internship"},
		{"Co-op - Supply Chain", "internship"}, {"Accounting, Co-op", "internship"}, {"Human Resources - Co-op", "internship"},
		{"Full/Part Time Barista", "full_time"}, {"Full or Part-Time Nurse", "full_time"}, {"Yarı/Tam Zamanlı Garson", "full_time"},
		{"Avukat (Stajı Tamamlanmış)", "full_time"}, {"Stajı Bitmiş Avukat", "full_time"},
	} {
		if got := ClassifyEmployment(c[0], model.EmploymentFullTime); string(got) != c[1] {
			t.Errorf("%q (board: full time) is %q, want %q", c[0], got, c[1])
		}
	}
}
