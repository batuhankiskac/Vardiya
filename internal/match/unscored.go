package match

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// UnscoredEligible finds open, untriaged jobs that have no score yet and
// returns how many exist in total and the ids (newest first, at most
// contract.MaxJobBatch) that pass the user's hard filters. Hard filters run in
// code and never call an LLM. A nil or empty profile yields no eligible ids:
// without preferences nothing can be called "suitable", and matching needs a
// profile.
func UnscoredEligible(ctx context.Context, st *store.Store, prof *profile.Profile, now time.Time) (total int, eligible []int64, err error) {
	total, rows, err := unscoredRows(ctx, st, prof, false, now)
	for _, r := range rows {
		eligible = append(eligible, r.Job.ID)
	}
	return total, eligible, err
}

// Recheck applies the hard filters again to the excluded jobs one of whose fields
// has changed since: a job they still exclude keeps its mark, any other is new
// again. It never calls a provider.
func Recheck(ctx context.Context, st *store.Store, prof *profile.Profile, now time.Time) error {
	if prof == nil || prof.Empty() {
		return nil
	}
	ids, err := st.DoubtedMatchIDs(ctx)
	if err != nil {
		return err
	}
	for part := range slices.Chunk(ids, contract.MaxJobBatch) {
		rows, err := st.MatchRows(ctx, part)
		if err != nil {
			return err
		}
		for _, r := range rows {
			f := HardFilters(prof, r.Job, now)
			if f.Passed {
				err = st.ClearExclusion(ctx, r.Job.ID)
			} else {
				err = st.SaveMatch(ctx, r.Job.ID, store.MatchRecord{Status: model.MatchFilteredOut, Reasons: model.MatchReasons{Filter: f}, Profile: profile.MatchVersion(prof), At: model.FormatTime(now)})
			}
			if err != nil && !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
	}
	return nil
}

// maxUnscoredRead bounds what one look at the unscored jobs reads.
const maxUnscoredRead = 10 * contract.MaxJobBatch

// unscoredRows loads what UnscoredEligible and Unscored look at.
func unscoredRows(ctx context.Context, st *store.Store, prof *profile.Profile, textless bool, now time.Time) (total int, eligible []store.MatchRow, err error) {
	if err := Recheck(ctx, st, prof, now); err != nil {
		return 0, nil, err
	}
	ids, total, err := st.UnscoredIDs(ctx, textless, maxUnscoredRead)
	if err != nil || prof == nil || prof.Empty() || len(ids) == 0 {
		return total, nil, err
	}
	// In parts: thousands of newer jobs that the filters exclude must not hide
	// the suitable ones behind them.
	for part := range slices.Chunk(ids, contract.MaxJobBatch) {
		rows, err := st.MatchRows(ctx, part)
		if err != nil {
			return total, nil, err
		}
		for _, r := range rows {
			if HardFilters(prof, r.Job, now).Passed {
				eligible = append(eligible, r)
			}
		}
		if len(eligible) >= contract.MaxJobBatch {
			return total, eligible[:contract.MaxJobBatch], nil
		}
	}
	return total, eligible, nil
}
