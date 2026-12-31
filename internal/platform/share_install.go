package platform

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// An app a link brought waits for the server's administrator: nothing of it
// runs, nor is shown to anyone, until they read what it asks in the window any
// app is installed by, and install it. One Leafen's own list has is installed
// from that list, whatever the file holds; one that goes by its repository from
// there; and any other from its package, kept here meanwhile. However it comes
// to be installed — from the window, or by itself from elsewhere — the part is
// in once it is.

// broughtRoute reads an app a link brought, by the bringing in and its part's number.
const broughtRoute = ownPrefix + "api/apps/brought/{bringIn}/{part}"

// broughtKept is how long an app waits here with its package. A bringing in
// that goes on past it puts it here again.
const broughtKept = 30 * 24 * time.Hour

// broughtID names a brought app: its bringing in and its part there.
func broughtID(bringIn string, part int) string { return bringIn + "/" + strconv.Itoa(part) }

// broughtTurn is what bringing in an app keeps from one turn to the next.
type broughtTurn struct {
	Named namedApp `json:"named"`
}

// broughtRef is what an app that came in is found by again.
type broughtRef struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	// Here says it was installed before this brought it, and Name what it is called.
	Here bool              `json:"here,omitempty"`
	Name map[string]string `json:"name"`
}

func (service *Service) bringApp(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error) {
	state, id := broughtTurn{}, broughtID(bringing.ID, bringing.Part.N)
	first := len(bringing.State) == 0
	if !first {
		if err := json.Unmarshal(bringing.State, &state); err != nil {
			return bringin.Turn{}, err
		}
	} else {
		brought, err := readBroughtApp(bringing.Open)
		if err != nil {
			return bringin.Turn{}, err
		}
		state.Named = brought.named
	}
	if app, held := service.installedByID(state.Named.ID); held {
		if _, err := service.records().ExecContext(ctx, `DELETE FROM apps_brought WHERE id = ?`, id); err != nil {
			return bringin.Turn{}, err
		}
		ref, err := json.Marshal(broughtRef{ID: app.manifest.ID, Slug: app.manifest.Slug, Here: first, Name: app.manifest.Name})
		return bringin.Turn{Done: 1, Total: 1, End: &bringin.Brought{N: bringing.Part.N, Kind: bringing.Part.Kind,
			Opens: Prefix + app.manifest.Slug + "/", Ref: ref}}, err
	}
	language := service.language(ctx, bringing.By)
	if state.Named.Listed && state.Named.Repo == "" {
		if _, listed := service.listedHere(ctx, state.Named.ID); !listed {
			return bringin.Turn{}, shareRefused("app_not_listed", meant.ShareAppNotListed(meant.Name(nameIn(state.Named.Name, language))))
		}
	}
	if err := service.keepBrought(ctx, id, bringing, state.Named); err != nil {
		return bringin.Turn{}, err
	}
	kept, err := json.Marshal(state)
	return bringin.Turn{State: kept, Total: 1, WaitsAdministrator: true,
		Waits: &bringin.Need{App: service.refOf(ctx, state.Named, bringing.Part.N, language)}}, err
}

// keepBrought keeps an app a link brought for the administrator to read, and
// lets go of those no one installed in broughtKept.
func (service *Service) keepBrought(ctx context.Context, id string, bringing bringin.Bringing, named namedApp) error {
	kept := 0
	if err := service.records().QueryRowContext(ctx, `SELECT COUNT(*) FROM apps_brought WHERE id = ?`, id).Scan(&kept); err != nil || kept > 0 {
		return err
	}
	brought, err := readBroughtApp(bringing.Open)
	if err != nil {
		return err
	}
	names, err := json.Marshal(named.Name)
	if err != nil {
		return err
	}
	how, now := "", appNow()
	if brought.data == nil {
		raw, err := json.Marshal(brought.named)
		if err != nil {
			return err
		}
		how = string(raw)
	}
	tx, err := service.records().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM apps_brought WHERE brought_at < ?`, stamp(now.Add(-broughtKept))); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO apps_brought (id, app_id, name, version, named, package, host, brought_by, brought_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, named.ID, string(names), named.Version, how, append([]byte{}, brought.data...), bringing.From, bringing.By, stamp(now)); err != nil {
		return err
	}
	return tx.Commit()
}

// broughtPackage is the package an administrator is asked about for an app a
// link brought, and where it is from.
func (service *Service) broughtPackage(ctx context.Context, request *http.Request, read catalogRead) (Package, source, *account.AppRefusal) {
	refused := func(status int, code, message string) (Package, source, *account.AppRefusal) {
		return Package{}, source{}, &account.AppRefusal{Status: status, Body: refusalBody(code, message)}
	}
	id, how, data, host := request.PathValue("bringIn")+"/"+request.PathValue("part"), "", []byte(nil), ""
	appID := ""
	err := service.records().QueryRowContext(ctx, `SELECT app_id, named, package, host FROM apps_brought WHERE id = ?`, id).Scan(&appID, &how, &data, &host)
	if errors.Is(err, sql.ErrNoRows) {
		return refused(http.StatusNotFound, "brought_app_not_found", "No app a link brought waits here by that name.")
	}
	if err != nil {
		return refused(http.StatusInternalServerError, "brought_app_unread", "What a link brought couldn't be read.")
	}
	// Leafen's own list first, whatever the file holds: it is that version that was reviewed.
	if _, listed := service.listedHere(ctx, appID); listed {
		asked := catalogAsked{Catalog: officialCatalog, App: appID}
		pack, got, err := service.catalogPackage(ctx, asked, read)
		if errors.Is(err, errCatalogChanged) {
			return refused(http.StatusConflict, "catalog_package_changed", catalogChangedRefusal)
		}
		if err != nil {
			return Package{}, source{}, packageRefused("catalog_package_refused", err)
		}
		return pack, asked.source(got), nil
	}
	named := namedApp{}
	if how != "" && json.Unmarshal([]byte(how), &named) != nil {
		return refused(http.StatusInternalServerError, "brought_app_unread", "What a link brought couldn't be read.")
	}
	from := source{Kind: sourceLink, Host: host}
	if named.Repo != "" {
		if service.checks.GitHubPackage == nil {
			return refused(http.StatusNotImplemented, "github_unavailable", "This server installs no apps from GitHub.")
		}
		got, err := service.checks.GitHubPackage(ctx, named.Repo, account.PackageKindServiceApp)
		if refusal := (*account.GitHubRefusal)(nil); errors.As(err, &refusal) {
			return refused(http.StatusBadRequest, refusal.Reason, refusal.Message)
		}
		if err != nil {
			return refused(http.StatusBadRequest, "github_package_refused", err.Error())
		}
		data, from = got.Data, source{Kind: sourceGitHub, Repo: got.Repo, Tag: got.Tag}
	}
	if len(data) == 0 {
		return refused(http.StatusNotFound, "brought_app_not_listed", "The list of apps on this server doesn't have this app.")
	}
	pack, err := service.readForHere(data)
	if err != nil {
		return pack, from, packageRefused("package_invalid", err)
	}
	if named.Repo != "" && (pack.Manifest.ID != appID || pack.SignedBy != named.SignedBy) {
		return refused(http.StatusConflict, "github_release_other_app", "The repository's release is another app's, or another key signed it.")
	}
	return pack, from, nil
}

// checkBrought answers what an app a link brought is, as checkApp does a file's.
func (service *Service) checkBrought(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	pack, from, refusal := service.broughtPackage(request.Context(), request, readToReview)
	if refusal != nil {
		refuseAs(response, refusal)
		return
	}
	if err := service.installsHere(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	about := service.packageAbout(request.Context(), pack, from, service.language(request.Context(), identity.UserID))
	about["digest"], about["source"] = pack.Digest, from
	answer(response, about)
}

// installBrought installs an app a link brought: the package its review read,
// by its digest.
func (service *Service) installBrought(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	asked := struct {
		Digest string `json:"digest"`
	}{}
	if err := readJSON(request, &asked); err != nil || asked.Digest == "" {
		refuse(response, http.StatusBadRequest, "digest_missing", `Name the package that was read as {"digest": "…"}.`)
		return
	}
	pack, from, refusal := service.broughtPackage(request.Context(), request, readReviewed)
	if refusal != nil {
		refuseAs(response, refusal)
		return
	}
	if pack.Digest != asked.Digest {
		refuse(response, http.StatusConflict, "package_changed", "The package changed since it was read: read it again.")
		return
	}
	if err := service.installsHere(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return
	}
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		refuse(response, http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
		return
	}
	if service.refusedRevoked(response, request.Context(), pack) {
		return
	}
	service.installReviewed(response, request, identity, pack, from, map[string]any{"source": from})
}

// undoApp takes an app away again that a link brought, while no one but who
// takes it away used it: its data stays as any removed app's does. One that was
// here before, or that people use, stays, and is said to.
func (service *Service) undoApp(ctx context.Context, by, _ string, brought bringin.Brought) (bringin.Turn, error) {
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return bringin.Turn{}, err
	}
	done := bringin.Brought{N: brought.N, Kind: brought.Kind}
	app, held := service.installedByID(ref.ID)
	if held {
		used, err := service.usedByOthers(ctx, app, by)
		if err != nil {
			return bringin.Turn{}, err
		}
		may, err := service.checks.Administrator(ctx, by)
		if err != nil {
			return bringin.Turn{}, err
		}
		if ref.Here || used || !may {
			name := nameIn(ref.Name, service.language(ctx, by))
			done.Opens = Prefix + app.manifest.Slug + "/"
			done.LeftOut = []bringin.LeftOut{{What: "app", Name: name, Count: 1, Why: meant.ShareAppStays(meant.Name(name))}}
		} else if err := service.remove(ctx, app.manifest.Slug, by); err != nil {
			return bringin.Turn{}, err
		}
	}
	return bringin.Turn{Done: 1, Total: 1, End: &done}, nil
}

// stopBrought stops an app a link brought, for everyone, as an administrator
// stops any: what a review of it was taken back of. It goes on once they turn
// it on again.
func (service *Service) stopBrought(ctx context.Context, by account.Identity, brought bringin.Brought) error {
	ref := broughtRef{}
	if err := json.Unmarshal(brought.Ref, &ref); err != nil {
		return err
	}
	app, held := service.installedByID(ref.ID)
	if !held {
		return nil
	}
	may, err := service.checks.Administrator(ctx, by.UserID)
	if err != nil {
		return err
	}
	if !may {
		return shareRefused("app_by_administrator", meant.ShareAppStoppedByAdministrator)
	}
	_, err = service.pauseBy(ctx, app.manifest.Slug, pausedByAdministrator, by.UserID, func(now *installed) bool { return now.manifest.ID == ref.ID && now.runs() })
	if errors.Is(err, errOtherwise) || errors.Is(err, errAppGone) {
		return nil // stopped, or gone, already
	}
	return err
}

// usedByOthers says whether anyone but one person used an app: ran it, or let it act as them.
func (service *Service) usedByOthers(ctx context.Context, app *installed, but string) (bool, error) {
	used := false
	err := service.records().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM app_people WHERE slug = ? AND user_id != ?)`,
		app.manifest.Slug, but).Scan(&used)
	return used, err
}
