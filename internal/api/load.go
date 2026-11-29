package api

import (
	"context"

	"github.com/jessehouwing/gh-actions-version/internal/rules"
	"github.com/jessehouwing/gh-actions-version/internal/state"
)

var _ rules.MarketplaceSource = (*Client)(nil)

// FileContents implements rules.MarketplaceSource ("" when the file does not exist).
func (c *Client) FileContents(ctx context.Context, path, ref string) (string, error) {
	content, found, err := c.GetFileContents(ctx, path, ref)
	if err != nil || !found {
		return "", err
	}
	return content, nil
}

// RootEntries implements rules.MarketplaceSource.
func (c *Client) RootEntries(ctx context.Context, ref string) ([]rules.MarketplaceDirEntry, error) {
	entries, err := c.GetDirectoryContents(ctx, "", ref)
	if err != nil {
		return nil, err
	}
	out := make([]rules.MarketplaceDirEntry, 0, len(entries))
	for _, e := range entries {
		out = append(out, rules.MarketplaceDirEntry{Name: e.Name, Type: e.Type})
	}
	return out, nil
}

// GetMarketplaceMetadata loads action metadata via the rules package parser.
func (c *Client) GetMarketplaceMetadata(ctx context.Context, ref string) (*state.MarketplaceMetadata, error) {
	return rules.LoadActionMarketplaceMetadata(ctx, c, ref)
}

// Load fetches tags, branches, releases and (unless cfg.CheckMarketplace is "none" or empty)
// marketplace metadata into a new State (Initialize-RepositoryData). Tags and branches are
// listed once; version refs and the 'latest' alias are picked out locally.
func Load(ctx context.Context, c *Client, cfg state.Config) (*state.State, error) {
	c.SetIgnoreVersions(cfg.IgnoreVersions)
	st := state.New()
	st.Owner, st.Repo, st.Host, st.Config = c.Repo.Owner, c.Repo.Name, c.Repo.Host, cfg
	st.RepoID, st.OwnerID = c.RepoID, c.OwnerID

	tags, err := c.GetTags(ctx, "")
	if err != nil {
		return nil, err
	}
	branches, err := c.GetBranches(ctx, "")
	if err != nil {
		return nil, err
	}
	st.Tags, st.Branches = splitVersionRefs(tags, &cfg), splitVersionRefs(branches, &cfg)
	c.TrackRefs(tags...)
	c.TrackRefs(branches...)

	if st.Releases, err = c.GetReleases(ctx); err != nil {
		return nil, err
	}
	if cfg.CheckImmutability != "" && cfg.CheckImmutability != "none" ||
		cfg.CheckMarketplace != "" && cfg.CheckMarketplace != "none" {
		stage := c.startProgress("Reading repository settings")
		result := "settings read"
		defer func() { stage.Done(result) }()
		if cfg.CheckImmutability != "" && cfg.CheckImmutability != "none" {
			enabled, settingErr := c.immutableEnabled(ctx)
			if settingErr != nil {
				reason := "unavailable"
				if StatusCode(settingErr) == 403 {
					reason = "permission denied"
				}
				st.SkippedChecks = append(st.SkippedChecks, state.SkippedCheck{
					Check: "immutable_releases_enabled", Reason: reason,
				})
			} else {
				st.ImmutableReleasesEnabled = &enabled
			}
		}
		if cfg.CheckMarketplace != "" && cfg.CheckMarketplace != "none" {
			if st.Marketplace, err = c.GetMarketplaceMetadata(ctx, ""); err != nil {
				result = "failed"
				return nil, err
			}
		}
	}
	return st, nil
}

// splitVersionRefs keeps version and latest refs, including path-prefixed families.
func splitVersionRefs(all []*state.VersionRef, cfg *state.Config) []*state.VersionRef {
	var out []*state.VersionRef
	for _, r := range all {
		name := r.Version[len(r.Family):]
		if cfg.AllowsFamily(r.Family) && (r.IsLatest || (len(name) > 0 && name[0] == 'v' && (r.IsMajor || r.IsMinor || r.IsPatch))) {
			out = append(out, r)
		}
	}
	return out
}
