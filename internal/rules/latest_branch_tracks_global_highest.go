package rules

import (
	"fmt"

	"github.com/jessehouwing/gh-actions-version/internal/actions"
	"github.com/jessehouwing/gh-actions-version/internal/state"
)

func latestHighest(st *state.State, cfg *state.Config, family string) *state.VersionRef {
	return highestPatchForFamily(st, family, cfg != nil && cfg.IgnorePreviewReleases)
}

func findLatest(refs []*state.VersionRef) []any {
	var out []any
	for _, r := range refs {
		if r.IsLatest && !r.IsIgnored {
			out = append(out, r)
		}
	}
	return out
}

// latestCheck passes when there is nothing to track or latest points at the global highest patch.
func latestCheck(item any, st *state.State, cfg *state.Config) bool {
	h := latestHighest(st, cfg, item.(*state.VersionRef).Family)
	return h == nil || item.(*state.VersionRef).Sha == h.Sha
}

func latestIssue(typ string, item any, st *state.State, cfg *state.Config) (*state.Issue, *state.VersionRef) {
	latest := item.(*state.VersionRef)
	h := latestHighest(st, cfg, latest.Family)
	if h == nil {
		return nil, nil
	}
	issue := state.NewIssue(typ, state.SeverityError,
		fmt.Sprintf("%s points to %s but should point to %s at %s", latest.Version, latest.Sha, h.Version, h.Sha))
	issue.Version = latest.Version
	issue.CurrentSha = latest.Sha
	issue.ExpectedSha = h.Sha
	return issue, h
}

func init() {
	Register(&Rule{
		Name:        "latest_branch_tracks_global_highest",
		Description: "Latest branch must point to the global highest patch version",
		Findings:    []FindingDef{{ID: "latest_branch_wrong_target", Summary: "The latest branch points to the wrong patch version"}},
		Priority:    30,
		Category:    "latest",
		Condition: func(st *state.State, cfg *state.Config) []any {
			if cfg == nil || cfg.FloatingVersionsUse != "branches" {
				return nil
			}
			return findLatest(st.Branches)
		},
		Check: latestCheck,
		CreateIssue: func(item any, st *state.State, cfg *state.Config) *state.Issue {
			issue, h := latestIssue("latest_branch_wrong_target", item, st, cfg)
			if issue != nil {
				issue.Action = actions.NewUpdateBranchAction(issue.Version, h.Sha, true)
			}
			return issue
		},
	})
}
