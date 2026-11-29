package rules

import (
	"fmt"
	"github.com/jessehouwing/gh-actions-version/internal/actions"
	"github.com/jessehouwing/gh-actions-version/internal/state"
)

func init() {
	Register(&Rule{
		Name:        "duplicate_latest_ref",
		Description: "The 'latest' version should not exist as both tag and branch simultaneously",
		Findings:    []FindingDef{{ID: "latest_tag_and_branch_both_exist", Summary: "The latest version exists as both a tag and a branch"}},
		Priority:    6,
		Category:    "ref_type",
		Condition: func(st *state.State, cfg *state.Config) []any {
			return findDuplicateRefs(st, func(v *state.VersionRef) bool { return v.IsLatest })
		},
		Check: func(item any, st *state.State, cfg *state.Config) bool { return false },
		CreateIssue: func(item any, st *state.State, cfg *state.Config) *state.Issue {
			name := item.(*DuplicateRef).Version
			var issue *state.Issue
			if floatingUse(cfg) == "tags" {
				issue = state.NewIssue("latest_tag_and_branch_both_exist", state.SeverityError,
					fmt.Sprintf("'%s' exists as both tag and branch. Branch will be deleted (floating-versions-use: tags)", name))
				issue.Action = actions.NewDeleteBranchAction(name)
			} else {
				issue = state.NewIssue("latest_tag_and_branch_both_exist", state.SeverityError,
					fmt.Sprintf("'%s' exists as both tag and branch. Tag will be deleted (floating-versions-use: branches)", name))
				issue.Action = actions.NewDeleteTagAction(name)
			}
			issue.Version = name
			return issue
		},
	})
}
