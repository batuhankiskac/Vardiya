package match

import (
	"context"
	"time"

	"github.com/batuhankiskac/vardiya/internal/contract"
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

// unscoredRows loads what UnscoredEligible and Unscored look at.
func unscoredRows(ctx context.Context, st *store.Store, prof *profile.Profile, textless bool, now time.Time) (total int, eligible []store.MatchRow, err error) {
	ids, total, err := st.UnscoredIDs(ctx, textless, contract.MaxJobBatch)
	if err != nil || prof == nil || prof.Empty() || len(ids) == 0 {
		return total, nil, err
	}
	rows, err := st.MatchRows(ctx, ids)
	if err != nil {
		return total, nil, err
	}
	for _, r := range rows {
		if HardFilters(prof, r.Job, now).Passed {
			eligible = append(eligible, r)
		}
	}
	return total, eligible, nil
}
