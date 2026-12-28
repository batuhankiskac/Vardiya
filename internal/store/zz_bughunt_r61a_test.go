// file: internal/store/zz_bughunt_r61a_test.go
package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Boards print the age of a posting in its text. One refresh of the copy between the
// merge and the undo, and the kept job keeps the text of the other posting.
func TestR61AUndoAfterARefreshTakesTheTextBack(t *testing.T) {
	for _, c := range []struct{ name, later string }{
		{"control: the text is the same", "Hemodiyaliz hemşiresi arıyoruz. 3 gün önce yayınlandı."},
		{"the age has changed", "Hemodiyaliz hemşiresi arıyoruz. 4 gün önce yayınlandı."},
	} {
		t.Run(c.name, func(t *testing.T) {
			var board model.Job
			s, kept, dup := r59bPair(t, func(a, b *model.Job) {
				a.DescriptionText, b.DescriptionText = "", "Hemodiyaliz hemşiresi arıyoruz. 3 gün önce yayınlandı."
				board = *b
			})
			r59bMust(t, s.MergeJobs(ctx, dup, kept, r59bDay2))
			board.DescriptionText = c.later
			_, err := s.ApplyFetch(ctx, board.CompanySlug, r59bDay2, []model.Job{board})
			r59bMust(t, err)
			r59bMust(t, s.UnmergeJob(ctx, dup))
			j, err := s.GetJob(ctx, kept)
			r59bMust(t, err)
			if j.DescriptionText != "" {
				t.Errorf("after the undo the job still has the text of the other posting: %q", j.DescriptionText)
			}
		})
	}
}
