package match

import (
	"context"
	"slices"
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

// maxUnscoredRead bounds what one look at the unscored jobs reads.
const maxUnscoredRead = 10 * contract.MaxJobBatch

// unscoredRows loads what UnscoredEligible and Unscored look at.
func unscoredRows(ctx context.Context, st *store.Store, prof *profile.Profile, textless bool, now time.Time) (total int, eligible []store.MatchRow, err error) {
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
