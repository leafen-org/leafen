package app

import (
	"context"
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a site's publish leaves out stays as the site has it: an agent or an
// app that sends the theme alone, beside what every publish names, empties
// neither the site's title, description and shortcuts nor its images and
// Analytics ID. Its switches for visitors and search engines stayed so
// already (applyPublicSitePreview). One sent empty is emptied, as the share
// window sends one a person cleared; a first publish has nothing to keep.

// publicSiteFieldsSent are the fields of a publish that may be left out
// without a word, nil for one that was, or that was sent as null.
type publicSiteFieldsSent struct {
	Title              *string  `json:"title"`
	Description        *string  `json:"description"`
	NavigationPageIDs  []string `json:"navigationPageIds"`
	PreviewImageFileID *string  `json:"previewImageFileId"`
	FaviconFileID      *string  `json:"faviconFileId"`
	GoogleAnalyticsID  *string  `json:"googleAnalyticsId"`
}

type publicSiteFieldsSentKey struct{}

// withPublicSiteFieldsSent carries which of its fields a call's publish
// sent. The server's own publishes send the site whole, and carry nothing.
func withPublicSiteFieldsSent(ctx context.Context, event *core.RequestEvent, input publicMutationInput) (context.Context, error) {
	if input.Action != publicMutationActionPublishSite {
		return ctx, nil
	}
	sent := publicSiteFieldsSent{}
	if err := event.BindBody(&sent); err != nil {
		return ctx, bodyRefusal(errPublicMutationInvalid, "sharing change", err)
	}
	return context.WithValue(ctx, publicSiteFieldsSentKey{}, sent), nil
}

// keepPublicSiteLeftOut is a publish with what its call left out as the site
// has it.
func keepPublicSiteLeftOut(
	ctx context.Context, app core.App, site storedPublicMutationSite, input publicMutationInput,
) (publicMutationInput, error) {
	sent, called := ctx.Value(publicSiteFieldsSentKey{}).(publicSiteFieldsSent)
	if !called || site.ID == "" {
		return input, nil
	}
	preview, err := loadPublicSitePreview(app, site.ID)
	if err != nil {
		return input, err
	}
	for _, field := range []struct {
		sent       *string
		value      *string
		siteHasNow string
	}{
		{sent.Title, &input.Title, site.Title}, {sent.Description, &input.Description, site.Description},
		{sent.PreviewImageFileID, &input.PreviewImageFileID, preview.PreviewImageFileID},
		{sent.FaviconFileID, &input.FaviconFileID, preview.FaviconFileID},
		{sent.GoogleAnalyticsID, &input.GoogleAnalyticsID, preview.GoogleAnalyticsID},
	} {
		if field.sent == nil {
			*field.value = field.siteHasNow
		}
	}
	if sent.NavigationPageIDs == nil {
		input.NavigationPageIDs = []string{}
		err = json.Unmarshal([]byte(site.NavigationPageIDs), &input.NavigationPageIDs)
	}
	return input, err
}

// publishPageSite publishes a page's site, or changes it.
func publishPageSite(
	ctx context.Context, app core.App, state storedPublicMutationState, input publicMutationInput, revision int, now time.Time,
) (storedPublicMutationState, string, error) {
	if state.SiteID != "" {
		site, err := loadPublicMutationSite(app, state.SiteID, state.WorkspaceID, state.PageID)
		if err != nil {
			return state, "", err
		}
		if input, err = keepPublicSiteLeftOut(ctx, app, site, input); err != nil {
			return state, "", err
		}
	}
	published, token, err := publishPublicMutationSite(app, state, input, revision, now)
	if err != nil {
		return published, token, err
	}
	return published, token, applyPublicSitePreview(app, published, input)
}
