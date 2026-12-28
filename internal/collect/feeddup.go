package collect

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/store"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

// SettingFeedDupCleanup is armed ('pending') by migration 0901 and set to
// 'done' once MergeFeedDuplicates has run.
const SettingFeedDupCleanup = "cleanup.feed_duplicates.0901"

// MergeFeedDuplicatesOnce runs MergeFeedDuplicates when the one-time marker is
// still pending. Call it at startup. It returns the number of merged rows.
func MergeFeedDuplicatesOnce(ctx context.Context, st *store.Store, now time.Time) (int, error) {
	if v, err := st.GetSetting(ctx, SettingFeedDupCleanup); err != nil || v != "pending" {
		return 0, nil
	}
	n, err := MergeFeedDuplicates(ctx, st, now)
	if err != nil {
		return n, err
	}
	return n, st.SetSetting(ctx, SettingFeedDupCleanup, "done")
}

// MergeFeedDuplicates folds feed-sourced jobs (aggregators, platforms) of a
// curated company into the same company's ATS job. A feed row matches when
// its employer equals a curated ATS company (by name or slug, spaces and
// punctuation ignored, like alignEmployerKeys) and the key
// slug|title|city is the key of an existing ATS job. Merging goes through
// Store.MergeJobs, so rows that are tracked or have an application package
// are left alone and every posting URL/source stays visible on the kept job.
func MergeFeedDuplicates(ctx context.Context, st *store.Store, now time.Time) (int, error) {
	cos, err := st.Companies(ctx)
	if err != nil {
		return 0, err
	}
	compact := func(s string) string { return strings.ReplaceAll(textnorm.Key(s), " ", "") }
	slugs := map[string]string{}
	for _, co := range cos {
		if co.ATS.IsFeed() {
			continue
		}
		slug, err := st.KeySlug(ctx, co)
		if err != nil {
			return 0, err
		}
		slugs[compact(co.Name)] = slug
		slugs[compact(co.Slug)] = slug
	}
	rows, err := st.DB().QueryContext(ctx, `SELECT id, source, company, title, city, canonical_key FROM jobs
		WHERE id NOT IN (SELECT job_id FROM job_merges)`)
	if err != nil {
		return 0, err
	}
	type feedRow struct {
		id                   int64
		company, title, city string
	}
	var feeds []feedRow
	atsByKey := map[string]int64{}
	for rows.Next() {
		var id int64
		var src, company, title, city, key string
		if err := rows.Scan(&id, &src, &company, &title, &city, &key); err != nil {
			rows.Close()
			return 0, err
		}
		if model.ATS(src).IsFeed() {
			feeds = append(feeds, feedRow{id, company, title, city})
		} else {
			atsByKey[key] = id
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, err
	}
	rows.Close()
	merged := 0
	for _, f := range feeds {
		slug, ok := slugs[compact(f.company)]
		if !ok {
			continue
		}
		target, ok := atsByKey[CanonicalKey(slug, f.title, f.city)]
		if !ok {
			continue
		}
		switch err := st.MergeJobs(ctx, f.id, target, model.FormatTime(now)); {
		case err == nil:
			merged++
		case errors.Is(err, store.ErrNotFound):
		default:
			// Tracked or packaged rows are refused on purpose; keep both visible.
			slog.Debug("feed duplicate not merged", "job", f.id, "reason", err)
		}
	}
	return merged, nil
}
