package store

import (
	"context"
	"database/sql"
	"strings"
)

// FunnelJob is the raw projection of one job used by the funnel report.
// HistoryStates holds the distinct "to_state" values recorded in
// job_state_history; UserState is the job's current state. MatchScore is nil
// unless the job has match_status = 'ranked'; filtered/prefiltered rows store
// 0 as a placeholder and are returned as nil.
type FunnelJob struct {
	ID            int64
	Source        string
	RoleCategory  string
	UserState     string
	MatchScore    *float64
	HistoryStates []string
}

// triedStates are the states of an application. One made for a copy that was merged since
// counts for the kept job; that the copy was hidden or saved does not.
const triedStates = `('applied', 'interview', 'offer', 'rejected')`

// FunnelJobs loads every job with the states it ever reached, its ranked
// score and grouping dimensions. Only match_status = 'ranked' rows carry a
// real score; other statuses return NULL so placeholder zeros never enter the
// funnel buckets or threshold samples. Jobs without history rows are returned
// with an empty HistoryStates slice. History only records transitions made
// after the tracker shipped; the current user_state is always included by the
// caller.
func (s *Store) FunnelJobs(ctx context.Context) ([]FunnelJob, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT j.id, j.source, j.role_category, j.user_state,
		CASE WHEN j.match_status = 'ranked' THEN j.match_score ELSE NULL END,
		COALESCE((SELECT GROUP_CONCAT(DISTINCT h.to_state) FROM job_state_history h WHERE h.job_id = j.id
			OR h.to_state IN `+triedStates+` AND h.job_id IN (SELECT m.job_id FROM job_merges m WHERE m.into_id = j.id)), '')
		FROM jobs j WHERE j.id NOT IN (SELECT job_id FROM job_merges) ORDER BY j.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []FunnelJob{}
	for rows.Next() {
		var j FunnelJob
		var score sql.NullFloat64
		var hist string
		if err := rows.Scan(&j.ID, &j.Source, &j.RoleCategory, &j.UserState, &score, &hist); err != nil {
			return nil, err
		}
		if score.Valid {
			j.MatchScore = new(score.Float64)
		}
		if hist != "" {
			for _, st := range strings.Split(hist, ",") {
				if st = strings.TrimSpace(st); st != "" {
					j.HistoryStates = append(j.HistoryStates, st)
				}
			}
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
