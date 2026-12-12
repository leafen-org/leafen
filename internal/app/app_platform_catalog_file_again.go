//go:build !leafen_noapps

package app

import (
	"bytes"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// A closed network's catalog is read again by bringing in its new file: a
// bundle signed with the key of a file catalog already trusted here replaces
// that catalog's index, packages and revocations and keeps its ID — its
// installs, the apps people may add themselves and the requests for them stay
// its own — under the name given now, as a catalog at an address read again
// takes its new index (refreshAppCatalog). Each file was a catalog of its own
// before: a second file of the same catalog listed its apps twice, a card each
// with its own "people may add it" setting. Catalogs of one key that files
// made so fold into the oldest the next time a file of that key comes. A
// catalog added again by an address already trusted with the same key is that
// catalog read again by the same rule: it was added a second time too, the
// same name, address and key on two rows.

// keepAppCatalogFile keeps a bundle's verified index as the file catalog of
// its key and answers that catalog's ID: the oldest such catalog's, the
// others folded into it, or a new one's.
func keepAppCatalogFile(app core.App, name, keyText string, index []byte, actorID string, now time.Time) (string, error) {
	return keepAppCatalogOfKey(app, "file", "", name, keyText, index, actorID, now)
}

// keepAppCatalogAddress keeps an address's verified index as the catalog
// trusted at that address with that key, as keepAppCatalogFile does a file's;
// the official catalog keeps its own name.
func keepAppCatalogAddress(app core.App, name, address, keyText string, index []byte, actorID string, now time.Time) (string, error) {
	return keepAppCatalogOfKey(app, "url", address, name, keyText, index, actorID, now)
}

func keepAppCatalogOfKey(app core.App, source, address, name, keyText string, index []byte, actorID string, now time.Time) (string, error) {
	key, err := parseAppCatalogKey(keyText)
	if err != nil {
		return "", err
	}
	stored := []struct {
		ID        string `db:"id"`
		Kind      string `db:"kind"`
		PublicKey string `db:"public_key"`
	}{}
	if err := app.DB().NewQuery(`SELECT [[id]], [[kind]], [[public_key]] FROM {{leafen_app_catalogs}}
		WHERE [[source]] = {:source} AND ([[source]] = 'file' OR [[url]] = {:url}) ORDER BY [[created]], [[id]]`).
		Bind(dbx.Params{"source": source, "url": address}).All(&stored); err != nil {
		return "", err
	}
	same, official := []string{}, false
	for _, catalog := range stored {
		if held, err := parseAppCatalogKey(catalog.PublicKey); err == nil && bytes.Equal(held, key) {
			same = append(same, catalog.ID)
			official = official || (len(same) == 1 && catalog.Kind == "official")
		}
	}
	if len(same) == 0 {
		catalogID := security.RandomString(15)
		params := dbx.Params{
			"id": catalogID, "name": name, "kind": "partner", "source": source, "public_key": keyText,
			"index_json": string(index), "fetched_at": now.UnixMilli(), "created_by": actorID, "created": now.UnixMilli(),
		}
		if source == "url" {
			params["url"] = address
		}
		_, err := app.DB().Insert(appCatalogsTable, params).Execute()
		return catalogID, err
	}
	kept := same[0]
	params := dbx.Params{"public_key": keyText, "index_json": string(index), "fetched_at": now.UnixMilli(), "last_error": ""}
	if !official {
		params["name"] = name
	}
	if _, err := app.DB().Update(appCatalogsTable, params, dbx.HashExp{"id": kept}).Execute(); err != nil {
		return "", err
	}
	for _, folded := range same[1:] {
		if err := foldAppCatalog(app, folded, kept); err != nil {
			return "", err
		}
	}
	return kept, nil
}

// foldAppCatalog moves what names one catalog to another — the versions
// fetched from it, the apps people may add themselves, the requests for its
// apps — and lets the first go with its packages.
func foldAppCatalog(app core.App, from, into string) error {
	params := dbx.Params{"from": from, "into": into}
	for _, statement := range []string{
		`UPDATE {{leafen_app_packages}} SET [[catalog_id]] = {:into} WHERE [[catalog_id]] = {:from}`,
		`UPDATE {{leafen_app_allowlist}} SET [[catalog_id]] = {:into} WHERE [[catalog_id]] = {:from}`,
		`UPDATE {{leafen_app_requests}} SET [[catalog_id]] = {:into} WHERE [[catalog_id]] = {:from}`,
		`DELETE FROM {{leafen_app_catalog_packages}} WHERE [[catalog_id]] = {:from}`,
		`DELETE FROM {{leafen_app_catalogs}} WHERE [[id]] = {:from}`,
	} {
		if _, err := app.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
			return err
		}
	}
	return nil
}

// keepAppCatalogFilePackages lets go of a file catalog's packages its new
// index no longer names: what is installed keeps its own copy
// (leafen_app_packages).
func keepAppCatalogFilePackages(app core.App, catalogID string, digests []string) error {
	named := map[string]bool{}
	for _, digest := range digests {
		named[digest] = true
	}
	held := []string{}
	if err := app.DB().NewQuery(`SELECT [[sha256]] FROM {{leafen_app_catalog_packages}} WHERE [[catalog_id]] = {:catalog}`).
		Bind(dbx.Params{"catalog": catalogID}).Column(&held); err != nil {
		return err
	}
	for _, digest := range held {
		if named[digest] {
			continue
		}
		if _, err := app.DB().NewQuery(`DELETE FROM {{leafen_app_catalog_packages}} WHERE [[catalog_id]] = {:catalog} AND [[sha256]] = {:digest}`).
			Bind(dbx.Params{"catalog": catalogID, "digest": digest}).Execute(); err != nil {
			return err
		}
	}
	return nil
}
