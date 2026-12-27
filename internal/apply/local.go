package apply

import (
	"slices"
	"sort"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// Caps of a CV put together without a provider; the same the model is asked for.
const (
	localBullets        = 8
	localBulletsPerItem = 3
	localSkills         = 12
)

// LocalCV chooses the CV facts for a job without a provider: the bullets that
// share the most (and rarest) words with the posting, in the profile's own
// words. The latest job always keeps a bullet, so that the CV does not
// hide it behind an old one that happens to match.
func LocalCV(p *profile.Profile, j model.Job) (Selection, []Bullet) {
	idx, order := FactIndex(p)
	posting := strings.Join([]string{j.Title, j.Title, strings.Join(j.SkillsRequired, " "), strings.Join(j.SkillsNice, " "), contract.Clip(j.DescriptionText, maxJobChars)}, " ")
	query := map[string]float64{}
	for _, w := range match.Tokens(posting) {
		query[w] = min(query[w]+1, 3)
	}
	docs := make([][]string, len(order))
	for i, id := range order {
		f := idx[id]
		docs[i] = match.Tokens(strings.Join([]string{f.Item, f.Text, strings.Join(f.Tech, " ")}, " "))
	}
	bm := match.NewBM25(docs)
	score := make(map[string]float64, len(order))
	for i, id := range order {
		score[id] = bm.Score(query, i)
	}
	ranked := slices.Clone(order)
	sort.SliceStable(ranked, func(a, b int) bool { return score[ranked[a]] > score[ranked[b]] })

	picked := []string{}
	perItem := map[string]int{}
	take := func(id string) {
		if len(picked) < localBullets && perItem[idx[id].ItemID] < localBulletsPerItem && !slices.Contains(picked, id) {
			picked = append(picked, id)
			perItem[idx[id].ItemID]++
		}
	}
	if latest, ok := profile.LatestExperience(p); ok {
		for _, id := range ranked {
			if idx[id].ItemID == latest.ID {
				take(id)
				break
			}
		}
	}
	for _, id := range ranked {
		take(id)
	}
	sort.SliceStable(picked, func(a, b int) bool { return score[picked[a]] > score[picked[b]] })

	sel := NormalizeSelection(p, picked, postingSkills(p, j))
	keepBareExperience(p, &sel)
	// The editor lists bullets only, so what has none could not be added there.
	for _, pr := range p.Projects {
		if len(pr.Bullets) == 0 {
			sel.FactIDs = append(sel.FactIDs, pr.ID)
		}
	}
	for _, c := range p.Certifications {
		sel.FactIDs = append(sel.FactIDs, c.ID)
	}
	bullets := []Bullet{}
	for _, id := range sel.FactIDs {
		if f, ok := idx[id]; ok && !f.IsItem {
			bullets = append(bullets, Bullet{FactID: id, Text: f.Text})
		}
	}
	return sel, bullets
}

// postingSkills returns the IDs of the profile skills the posting mentions.
func postingSkills(p *profile.Profile, j model.Job) []string {
	_, names := match.LocalFit(p, j)
	out := []string{}
	for _, g := range p.Skills {
		for _, s := range g.Items {
			if slices.Contains(names, s.Name) && len(out) < localSkills {
				out = append(out, s.ID)
			}
		}
	}
	return out
}
