package app

import (
	"context"
	"slices"
	"strconv"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// What is said of a bringing in when no window of it is open: to its person,
// that it ended, and to the administrators, what someone's waits for.

const (
	// bringInNoticeParam is the address's mark that opens an import's own window.
	bringInNoticeParam = "bring"
	// bringInAskedAgain is how long an administrator who was asked isn't asked the same again.
	bringInAskedAgain = 24 * time.Hour
)

// tellBringInEnded tells a person that what they were bringing in is in, or stopped, once for each end.
func tellBringInEnded(app core.App, bring storedBringIn, parts []storedBringInPart) error {
	if bring.State != bringInDone {
		return tellBringIn(app, bring, string(bring.State), saysImportStopped, saysImportStoppedLine)
	}
	about, err := readKept[bringin.About](bring.AboutJSON)
	if err != nil {
		return err
	}
	// Its title is its sharer's to choose, and may read as Leafen's own words: it is quoted.
	line := saidWords{}
	if title := meant.Name(about.Title).Name; title != "" {
		line = saysImportNamed(saidText(title))
	}
	if left := len(slices.DeleteFunc(slices.Clone(parts), func(part storedBringInPart) bool { return part.FailureJSON == "" })); left > 0 {
		line = saysImportPartsLeft(left)
	}
	return tellBringIn(app, bring, string(bring.State), saysImportDone, line)
}

// tellBringIn puts a notice of a person's import in their inbox, which opens its own window.
func tellBringIn(app core.App, bring storedBringIn, of string, title, line saidWords) error {
	inbox, err := personNoticeInbox(app, bring.Owner, "")
	if err != nil || inbox == "" {
		return err
	}
	language, err := serverTextLanguage(app, bring.Owner, nil)
	if err != nil {
		return err
	}
	now := time.Now().UnixMilli()
	stamp := strconv.FormatInt(now, 10)
	notice := productNotificationProjection{
		ID: appNoticeID("import-"+of, bring.ID, stamp), EventID: appNoticeID("import-"+of+"-event", bring.ID, stamp),
		WorkspaceID: inbox, UserID: bring.Owner, Kind: "system", ActivityKey: jobEndedActivityPrefix + bring.ID + ":" + of + ":" + stamp,
		PageID: agentNoticePagePrefix + "import", Target: withAddressValue("/settings?section=import", bringInNoticeParam, bring.ID),
		OccurredAt: now, Personal: true,
	}.saying(language, title, line, moveSource{})
	_, err = upsertProductNotifications(context.Background(), app, []productNotificationProjection{notice}, now)
	return err
}

// askBringInAdministrator puts what a person's import waits for in the
// administrators' inboxes, the same once a day.
func askBringInAdministrator(ctx context.Context, app core.App, by account.Identity, bring storedBringIn, parts []storedBringInPart) error {
	administrators, err := serverAdministrators(app)
	if err != nil {
		return err
	}
	now, waits := time.Now(), false
	for _, part := range parts {
		if part.State != bringInPartWaiting {
			continue
		}
		wait, err := readKept[bringInWaits](part.WaitsJSON)
		if err != nil {
			return err
		}
		waits = true
		if wait.Need == nil || now.Sub(time.UnixMilli(wait.Asked)) < bringInAskedAgain {
			continue
		}
		if err := tellBringInNeeds(ctx, app, administrators, by, bring, *wait.Need, now); err != nil {
			return err
		}
		wait.Asked = now.UnixMilli()
		kept, err := keptJSON(wait)
		if err != nil {
			return err
		}
		if _, err := app.DB().Update("leafen_bring_in_parts", dbx.Params{"waits_json": kept},
			dbx.HashExp{"bring_in": bring.ID, "n": part.N, "state": bringInPartWaiting}).Execute(); err != nil {
			return err
		}
	}
	if !waits {
		return errBringInState
	}
	return nil
}

func tellBringInNeeds(ctx context.Context, app core.App, administrators []string, by account.Identity, bring storedBringIn, need bringin.Need, now time.Time) error {
	projections, activity := []productNotificationProjection{}, "import-needs:"+bring.ID+":"+bringInNeedKey(need)+":"+strconv.FormatInt(now.UnixMilli(), 10)
	for _, person := range administrators {
		inbox, err := personNoticeInbox(app, person, "")
		if err != nil {
			return err
		}
		if inbox == "" {
			continue
		}
		language, err := serverTextLanguage(app, person, nil)
		if err != nil {
			return err
		}
		name := saidText(meant.Name(by.Name).Name)
		title := saidWords{}
		switch {
		case need.Service != "":
			title = saysImportNeedsService(name, saidText(serviceTitle(need.Service)))
		case need.App != nil:
			title = saysImportNeedsApp(saidText(meant.Name(need.App.Name).Name), name)
		case need.Plugin != nil:
			title = saysImportNeedsApp(saidText(meant.Name(need.Plugin.Name).Name), name)
		}
		projections = append(projections, productNotificationProjection{
			ID: appNoticeID("import-needs", activity, person), EventID: appNoticeID("import-needs-event", activity),
			WorkspaceID: inbox, UserID: person, ActivityKey: activity, Kind: "system", ActorID: by.UserID, PageID: agentNoticePagePrefix + "import",
			Target: withAddressValue(appNoticeAdministratorTarget, bringInNoticeParam, bring.ID), OccurredAt: now.UnixMilli(), Personal: true,
		}.saying(language, title, saysImportNeedsLine, moveSource{}))
	}
	if len(projections) == 0 {
		return nil
	}
	_, err := upsertProductNotifications(ctx, app, projections, now.UnixMilli())
	return err
}

// bringInNeedKey names a need, for the same to be known again.
func bringInNeedKey(need bringin.Need) string {
	switch {
	case need.Service != "":
		return "service." + need.Service
	case need.App != nil:
		return "app." + need.App.ID
	case need.Plugin != nil:
		return "plugin." + need.Plugin.ID
	}
	return ""
}
