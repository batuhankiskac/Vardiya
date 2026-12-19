package autopilot

import (
	"context"
	"time"

	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// UnscoredScanCap bounds how many unscored jobs are checked against the hard
// filters (one DB read per job). It equals the largest batch "Eşleştir" accepts.
const UnscoredScanCap = 2000

// UnscoredEligible finds open, untriaged jobs that were never matched and
// returns how many exist in total and the ids (newest first, at most
// UnscoredScanCap) that pass the user's hard filters. Hard filters run in code
// and never call an LLM. A nil or empty profile yields no eligible ids: without
// preferences nothing can be called "suitable", and matching needs a profile.
func UnscoredEligible(ctx context.Context, st *store.Store, prof *profile.Profile, now time.Time) (total int, eligible []int64, err error) {
	ids, total, err := st.UnscoredIDs(ctx, UnscoredScanCap)
	if err != nil || prof == nil || prof.Empty() || len(ids) == 0 {
		return total, nil, err
	}
	rows, err := st.MatchRows(ctx, ids)
	if err != nil {
		return total, nil, err
	}
	for _, r := range rows {
		if match.HardFilters(prof, r.Job, now).Passed {
			eligible = append(eligible, r.Job.ID)
		}
	}
	return total, eligible, nil
}
