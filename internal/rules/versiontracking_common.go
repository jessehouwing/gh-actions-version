package rules

import (
	"fmt"
	"sort"

	"github.com/jessehouwing/gh-actions-version/internal/actions"
	"github.com/jessehouwing/gh-actions-version/internal/state"
)

// Shared helpers for the version_tracking rules.

type majorItem struct {
	Family string
	Major  int
}

type minorItem struct {
	Family       string
	Major, Minor int
	SourceSha    string // set when the minor is derived from a major ref without patches
}

type patchItem struct {
	Floating *state.VersionRef
	Expected string
}

// floatingIsBranches mirrors `floating-versions-use -eq 'branches'`; anything else behaves like tags.
func floatingIsBranches(cfg *state.Config) bool { return cfg.FloatingVersionsUse == "branches" }

func minorSeverity(cfg *state.Config) string {
	if cfg.CheckMinorVersion == "warning" {
		return state.SeverityWarning
	}
	return state.SeverityError
}

// eligiblePatches returns non-ignored patch refs, excluding prereleases when configured.
func eligiblePatches(st *state.State, cfg *state.Config) []*state.VersionRef {
	var out []*state.VersionRef
	for _, v := range st.AllRefs() {
		if v.IsPatch && !v.IsIgnored && !st.SelectionIgnored(v.Version) && (!cfg.IgnorePreviewReleases || !IsPrerelease(st, v)) {
			out = append(out, v)
		}
	}
	return out
}

func refExists(st *state.State, version string) bool {
	for _, v := range st.AllRefs() {
		if v.Version == version && !v.IsIgnored {
			return true
		}
	}
	return false
}

func missingMajors(st *state.State, cfg *state.Config) []any {
	seen := map[majorItem]bool{}
	var majors []majorItem
	for _, p := range eligiblePatches(st, cfg) {
		k := majorItem{Family: p.Family, Major: p.Major}
		if !seen[k] {
			seen[k] = true
			majors = append(majors, k)
		}
	}
	sort.Slice(majors, func(i, j int) bool {
		if majors[i].Family != majors[j].Family {
			return majors[i].Family < majors[j].Family
		}
		return majors[i].Major < majors[j].Major
	})
	var out []any
	for _, m := range majors {
		if !refExists(st, fmt.Sprintf("%sv%d", m.Family, m.Major)) {
			out = append(out, m)
		}
	}
	return out
}

func missingMinorsFromPatches(st *state.State, cfg *state.Config) []minorItem {
	seen := map[minorItem]bool{}
	var keys []minorItem
	for _, p := range eligiblePatches(st, cfg) {
		k := minorItem{Family: p.Family, Major: p.Major, Minor: p.Minor}
		if !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].Family != keys[j].Family {
			return keys[i].Family < keys[j].Family
		}
		if keys[i].Major != keys[j].Major {
			return keys[i].Major < keys[j].Major
		}
		return keys[i].Minor < keys[j].Minor
	})
	var out []minorItem
	for _, k := range keys {
		if !refExists(st, fmt.Sprintf("%sv%d.%d", k.Family, k.Major, k.Minor)) {
			out = append(out, k)
		}
	}
	return out
}

func shaOf(v *state.VersionRef) string {
	if v == nil {
		return ""
	}
	return v.Sha
}

func versionOf(v *state.VersionRef) string {
	if v == nil {
		return ""
	}
	return v.Version
}

func majorTracksCheck(item any, st *state.State, cfg *state.Config) bool {
	v := item.(*state.VersionRef)
	hp := highestPatchForMajor(st, v.Family, v.Major, cfg.IgnorePreviewReleases)
	return hp == nil || v.Sha == hp.Sha
}

func minorTracksCheck(item any, st *state.State, cfg *state.Config) bool {
	v := item.(*state.VersionRef)
	hp := highestPatchForMinor(st, v.Family, v.Major, v.Minor, cfg.IgnorePreviewReleases)
	return hp == nil || v.Sha == hp.Sha
}

func majorTracksIssue(item any, st *state.State, cfg *state.Config, branch bool) *state.Issue {
	v := item.(*state.VersionRef)
	hp := highestPatchForMajor(st, v.Family, v.Major, cfg.IgnorePreviewReleases)
	finding := "major_tag_wrong_target"
	if branch {
		finding = "major_branch_wrong_target"
	}
	return trackIssue(finding, state.SeverityError, v, hp, branch)
}

func minorTracksIssue(item any, st *state.State, cfg *state.Config, branch bool) *state.Issue {
	v := item.(*state.VersionRef)
	hp := highestPatchForMinor(st, v.Family, v.Major, v.Minor, cfg.IgnorePreviewReleases)
	finding := "minor_tag_wrong_target"
	if branch {
		finding = "minor_branch_wrong_target"
	}
	return trackIssue(finding, minorSeverity(cfg), v, hp, branch)
}

func trackIssue(typ, severity string, v, hp *state.VersionRef, branch bool) *state.Issue {
	issue := state.NewIssue(typ, severity,
		fmt.Sprintf("%s points to %s but should point to %s at %s", v.Version, v.Sha, versionOf(hp), shaOf(hp)))
	issue.Version = v.Version
	issue.CurrentSha = v.Sha
	issue.ExpectedSha = shaOf(hp)
	if branch {
		issue.Action = actions.NewUpdateBranchAction(v.Version, shaOf(hp), true)
	} else {
		issue.Action = actions.NewUpdateTagAction(v.Version, shaOf(hp), true)
	}
	return issue
}

func majorMissingIssue(item any, st *state.State, cfg *state.Config, branch bool) *state.Issue {
	it := item.(majorItem)
	version := fmt.Sprintf("%sv%d", it.Family, it.Major)
	hp := highestPatchForMajor(st, it.Family, it.Major, cfg.IgnorePreviewReleases)
	prefix := ""
	if branch {
		prefix = "Major version branch "
	}
	finding := "major_tag_missing"
	if branch {
		finding = "major_branch_missing"
	}
	issue := state.NewIssue(finding, state.SeverityError,
		fmt.Sprintf("%s%s does not exist. It should point to %s at %s", prefix, version, versionOf(hp), shaOf(hp)))
	issue.Version = version
	issue.ExpectedSha = shaOf(hp)
	if branch {
		issue.Action = actions.NewCreateBranchAction(version, shaOf(hp))
	} else {
		issue.Action = actions.NewCreateTagAction(version, shaOf(hp))
	}
	return issue
}
