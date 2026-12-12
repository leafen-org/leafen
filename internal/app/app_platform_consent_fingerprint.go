package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Approvals kept by a fingerprint — a person's consent to an app they added
// themselves, a public address an administrator opened — name the version
// they were given for by its fingerprint (appPermissionsHash). One kept for a
// version whose approvals are the same as the installed one's still covers
// it: an update that changed only words people read, or one kept while an
// earlier Leafen took the fingerprint otherwise (appFingerprintGenerations).
// An update carries such approvals to the version it installs, with when
// they were given, so no one is asked again to agree to the list they agreed
// to and no address closes over it; a consent kept for a version installed
// before is carried the same way at its person's next opening.

// appApprovedVersion is the kept version of the app whose fingerprint, as
// Leafen takes it now or took it before, is the one an approval keeps; found
// is false when that version is no longer kept.
func appApprovedVersion(app core.App, appID, kept string) (packageHash string, manifest appManifest, found bool, err error) {
	hashes := []string{}
	if err := app.DB().NewQuery(`SELECT [[hash]] FROM {{leafen_app_packages}} WHERE [[app_id]] = {:app} ORDER BY [[created]] DESC`).
		Bind(dbx.Params{"app": appID}).Column(&hashes); err != nil {
		return "", appManifest{}, false, err
	}
	for _, hash := range hashes {
		_, version, err := loadAppPackage(app, hash)
		if storageFailure(err) {
			return "", appManifest{}, false, err
		}
		if err != nil {
			continue
		}
		for _, generation := range appFingerprintGenerations {
			if appPermissionsFingerprint(version, generation) == kept {
				return hash, version, true, nil
			}
		}
	}
	return "", appManifest{}, false, nil
}

// appKeptApprovalCovers says whether an approval kept as a fingerprint
// covers the installed version, whose manifest is given: its version's
// approvals, as Leafen takes them now, are the installed one's.
func appKeptApprovalCovers(app core.App, appID, kept string, installed appManifest) (bool, error) {
	_, approved, found, err := appApprovedVersion(app, appID, kept)
	if err != nil || !found {
		return false, err
	}
	return appPermissionsHash(approved) == appPermissionsHash(installed), nil
}

// carryAppConsent says whether a person's consent kept for another version
// covers the installed one, whose manifest is given: then it is kept for the
// installed version, with the time it was given.
func carryAppConsent(app core.App, install storedAppInstall, installed appManifest, personID, consented string) (bool, error) {
	covers, err := appKeptApprovalCovers(app, install.AppID, consented, installed)
	if err != nil || !covers {
		return false, err
	}
	_, err = app.DB().NewQuery(`UPDATE {{leafen_app_consents}} SET [[permissions_hash]] = {:hash}
		WHERE [[install_id]] = {:install} AND [[person_id]] = {:person} AND [[permissions_hash]] = {:consented}`).Bind(dbx.Params{
		"hash": install.PermissionsHash, "install": install.ID, "person": personID, "consented": consented}).Execute()
	return err == nil, err
}

// carryAppApprovals keeps for the version an update installed each consent
// and opened public address kept for another version that covers it.
func carryAppApprovals(app core.App, install storedAppInstall, installed appManifest) error {
	kept := []string{}
	if err := app.DB().NewQuery(`SELECT [[permissions_hash]] FROM {{leafen_app_consents}} WHERE [[install_id]] = {:install} AND [[permissions_hash]] != {:hash}
		UNION SELECT [[permissions_hash]] FROM {{leafen_app_endpoint_public}} WHERE [[install_id]] = {:install} AND [[permissions_hash]] != {:hash}`).
		Bind(dbx.Params{"install": install.ID, "hash": install.PermissionsHash}).Column(&kept); err != nil {
		return err
	}
	for _, hash := range kept {
		covers, err := appKeptApprovalCovers(app, install.AppID, hash, installed)
		if err != nil {
			return err
		}
		if !covers {
			continue
		}
		for _, table := range []string{"leafen_app_consents", "leafen_app_endpoint_public"} {
			if _, err := app.DB().NewQuery(`UPDATE {{` + table + `}} SET [[permissions_hash]] = {:hash}
				WHERE [[install_id]] = {:install} AND [[permissions_hash]] = {:kept}`).Bind(dbx.Params{
				"hash": install.PermissionsHash, "install": install.ID, "kept": hash}).Execute(); err != nil {
				return err
			}
		}
	}
	return nil
}

// recordAppInstallChange records an install or an update as installAppPackage
// made it, an update carrying the approvals that cover its version first.
func recordAppInstallChange(app core.App, install storedAppInstall, manifest appManifest, action, actorID string) error {
	if action == "update" {
		if err := carryAppApprovals(app, install, manifest); err != nil {
			return err
		}
	}
	return recordAppAudit(app, install, action, actorID, map[string]any{"version": manifest.Version, "packageHash": install.PackageHash})
}
