package platform

import (
	"context"
	"io"
	"maps"
	"net/http"
)

// A package an administrator sends: read, looked at before it is installed,
// and installed.

// sentPackage reads the package an administrator sent, its zip the request's
// body, and checks that it could be installed here: a version comes from the
// maker of the version installed — a package signed by another key, or none,
// never replaces a signed app, nor takes the data a signed app left. It
// answers the refusal itself.
func (service *Service) sentPackage(response http.ResponseWriter, request *http.Request) (Package, bool) {
	body, err := io.ReadAll(io.LimitReader(request.Body, MaxPackageBytes+1))
	if err != nil {
		refuse(response, http.StatusBadRequest, "package_unread", "The package didn't arrive whole.")
		return Package{}, false
	}
	pack, err := service.readForHere(body)
	if err != nil {
		refuseAs(response, packageRefused("package_invalid", err))
		return pack, false
	}
	if err := service.installsHere(request.Context(), pack); err != nil {
		refuseInstall(response, pack, err)
		return pack, false
	}
	return pack, true
}

// checkApp answers what a package is, installing nothing: what its
// administrator reads before they install it.
func (service *Service) checkApp(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	pack, ok := service.sentPackage(response, request)
	if !ok {
		return
	}
	answer(response, service.packageAbout(request.Context(), pack, source{Kind: sourceFile}, service.language(request.Context(), identity.UserID)))
}

// packageAbout is what a package is, as its administrator reads it before
// they install it from a source: who made it, what this version changed, what
// it asks (askedBy, with the services it uses and the other apps' actions in
// full), and what is installed of it now — with the fields a window made
// before that list reads (asked_before.go).
func (service *Service) packageAbout(ctx context.Context, pack Package, from source, language string) map[string]any {
	manifest := pack.Manifest
	asks, boxes := service.askedBy(ctx, pack, from, language)
	next := service.askedAsIn(ctx, pack, language)
	about := map[string]any{"id": manifest.ID, "slug": manifest.Slug, "name": manifest.NameIn(language), "version": manifest.Version,
		"signedBy": pack.SignedBy, "devices": manifest.devices(), "license": manifest.License, "changes": nameIn(manifest.Changes, language), "description": nameIn(manifest.Description, language),
		"asks": asks, "boxes": boxes, "reads": manifest.readsOf(), "reviewed": from.Reviewed, "uses": service.usesOnceIn(manifest, service.usesOf(ctx, manifest, language), language),
		"unready": service.unready(ctx, pack, next), "toGive": service.newToGive(next), "drive": service.driveFor(manifest)}
	maps.Copy(about, askedBefore(asks, manifest, language))
	// What it runs of other apps, and they of it, with what installing it lets (links.go).
	// dropped read: unread, the review says nothing of them, and the install lets none that can't be undone
	if links, err := service.linksReviewed(ctx, pack, language); err == nil && len(links) > 0 {
		about["links"] = links
	}
	// What the review asks of the guests it takes, the box as it opens (guest_lets.go).
	if line := service.guestsLineOf(ctx, pack, from, language); line != nil {
		about["guestLinks"] = line
	}
	// How many people it asks again, by the boxes that do (asks_again.go).
	// dropped read: unread, the review says nothing of them; each hears it on their own page of the app
	if people, err := service.countsAgain(ctx).byInstall(pack, from, language); err == nil && len(people) > 0 {
		about["asksAgain"] = people
	}
	// Whether people may give it the accounts of theirs it asks for, the box as it opens (people_give.go); "credentials" is a field of an older window's.
	if box := service.peopleGiveOf(ctx, manifest); box != nil {
		about["peopleGive"] = box
	}
	if manifest.Developer != nil {
		about["developer"] = manifest.Developer.Name
	}
	if service.nameClaimed(manifest, from) {
		about["nameClaimed"] = true
	}
	if service.developerClaimed(manifest, from) {
		about["developerClaimed"] = true
	}
	if why := service.revocations(ctx).Revoked(pack.SignedBy, pack.Digest); why != "" {
		about["revoked"] = why
	}
	if app, held := service.app(manifest.Slug); held {
		was := map[string]any{"version": app.manifest.Version, "source": app.source, "change": service.changeOf(app, pack)}
		maps.Copy(was, service.installedBefore(ctx, app.manifest, language))
		about["installed"] = was
	} else if left, _, err := service.removedApp(ctx, manifest.Slug); err == nil {
		// Who may use it as it is installed, unless its review says otherwise: those who could before it was removed.
		if who, err := service.audienceViewed(ctx, left.audience); err == nil {
			about["who"] = who
		}
	}
	return about
}

// installApp installs a package, or a new version of an app installed. One
// not signed is installed only when the administrator says they trust its
// maker (?trust=unsigned).
func (service *Service) installApp(response http.ResponseWriter, request *http.Request) {
	identity, ok := service.administratorThemself(response, request)
	if !ok {
		return
	}
	pack, ok := service.sentPackage(response, request)
	if !ok {
		return
	}
	if pack.SignedBy == "" && request.URL.Query().Get("trust") != "unsigned" {
		refuse(response, http.StatusConflict, "unsigned_needs_trust", unsignedRefusal)
		return
	}
	if service.refusedRevoked(response, request.Context(), pack) {
		return
	}
	service.installReviewed(response, request, identity, pack, source{Kind: sourceFile}, map[string]any{})
}
