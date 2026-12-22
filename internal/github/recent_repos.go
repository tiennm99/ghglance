package github

import (
	"sort"
	"time"
)

// recentWeeks is how many rolling 7-day bins RecentRepo.Weeks holds.
const recentWeeks = len(RecentRepo{}.Weeks)

// countWeek adds a commit dated t to its rolling 7-day bin, the last of which
// ends now. A commit outside the bins is left out.
func (w *historyWalk) countWeek(now, t time.Time) {
	i := recentWeeks - 1 - int(now.Sub(t)/(7*24*time.Hour))
	if i >= 0 && i < recentWeeks {
		w.weeks[i]++
	}
}

// noteLast records the committer date of the page's last commit. History is
// read newest committer date first, so no commit further on is newer.
func (w *historyWalk) noteLast(h historyPage) {
	if len(h.Nodes) == 0 {
		return
	}
	if t, err := time.Parse(time.RFC3339, h.Nodes[len(h.Nodes)-1].CommittedDate); err == nil {
		w.lastCommitted = t
	}
}

// recentRepos lists the walked repos that have a commit in the weekly bins,
// most commits first, ties by owner/name. A repo is capped when the walk
// ended at the commit cap before its committer dates left the bins: unread
// commits may still fall in them. The author date a commit may be binned by
// is no guide, since a rebased old commit sits among the newest ones.
func recentRepos(walks []*historyWalk, now time.Time, maxPerRepo int) []RecentRepo {
	oldest := now.Add(-time.Duration(recentWeeks) * 7 * 24 * time.Hour)
	var out []RecentRepo
	for _, w := range walks {
		r := RecentRepo{Repo: w.repo, Weeks: w.weeks}
		for _, n := range w.weeks {
			r.Total += n
		}
		if r.Total == 0 {
			continue
		}
		r.Capped = reachedCommitCap(w.seen, maxPerRepo) && w.lastCommitted.After(oldest)
		out = append(out, r)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Total != out[j].Total {
			return out[i].Total > out[j].Total
		}
		return out[i].Repo.Owner+"/"+out[i].Repo.Name < out[j].Repo.Owner+"/"+out[j].Repo.Name
	})
	return out
}
