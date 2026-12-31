package platform

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
)

// What came into the apps from outside, by a link of another Leafen's: what
// someone set up in one, a form or a board's columns, and the files with it. An
// agent that is given one asks its person before it sends anything outside
// (app.Service's AgentSends). An app itself is the administrator's, who
// installed it.

// tellsApart is what an app may call a setup by that is found again in what the
// app answers.
var tellsApart = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// cameIntoApp names all an app has as one thing a setup came into: an app that
// calls the setup by nothing that tells it apart is read as a whole.
func cameIntoApp(appID string) string { return "app:" + appID }

// cameByLink are those of some things that came in (bringin.Service's Came).
func (service *Service) cameByLink(ctx context.Context, by account.Identity, parts []bringin.PartIn, asked bringin.Asked) ([]bringin.Came, error) {
	came := []bringin.Came{}
	for _, part := range parts {
		if part.Brought.Kind != bringin.KindSetup || len(part.Brought.Ref) == 0 {
			continue
		}
		ref := setupRef{}
		if err := json.Unmarshal(part.Brought.Ref, &ref); err != nil {
			return nil, err
		}
		known := []string{ref.Ref}
		if !tellsApart.MatchString(ref.Ref) {
			known = []string{cameIntoApp(ref.App)}
		}
		known = slices.AppendSeq(known, maps.Values(ref.Files))
		name := ""
		if app, installed := service.installedByID(ref.App); installed && by.UserID != "" {
			name = app.manifest.NameIn(service.language(ctx, by.UserID))
		}
		for _, id := range asked.IDs {
			if id != "" && slices.Contains(known, id) {
				came = append(came, bringin.Came{ID: id, Of: part.Of, Name: name})
			}
		}
	}
	return came, nil
}

// AgentNames is the app a request asks (app.Service's AgentNames).
func (service *Service) AgentNames(request *http.Request) ([]string, error) {
	slug, _, _ := strings.Cut(strings.TrimPrefix(request.URL.Path, Prefix), "/")
	app, found := service.app(slug)
	if !found {
		return nil, nil
	}
	return []string{cameIntoApp(app.manifest.ID)}, nil
}
