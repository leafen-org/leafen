//go:build !leafen_noapps

package app

import (
	"archive/zip"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A file catalog's package is its row's bytes followed by its parts in order
// (app_catalog_package_parts_schema.go): the row holds the first part, and a
// package kept before is whole in its row, with no parts. A bundle's package
// is written a part at a time as it is read from the bundle, and read a part
// at a time for its review, so one of hundreds of megabytes never stands
// whole in a small server's memory — as one value of a row would, again in
// the database's own copy of it, both on the way in and on the way out.

// appCatalogPackagePartBytes is how much of a package one part holds.
const appCatalogPackagePartBytes = 4 << 20

// digestAppCatalogPackage reads a bundle's package through, as far as a
// package may go, for its SHA-256.
func digestAppCatalogPackage(entry *zip.File) (string, error) {
	if entry.UncompressedSize64 > uint64(appPackageMaxBytes) {
		return "", refuse(errAppCatalogInvalid, "the bundle's %s is over %d bytes", entry.Name, appPackageMaxBytes)
	}
	opened, err := entry.Open()
	if err != nil {
		return "", refuse(errAppCatalogInvalid, "the bundle's %s can't be read", entry.Name)
	}
	defer opened.Close()
	digest := sha256.New()
	read, err := io.Copy(digest, io.LimitReader(opened, appPackageMaxBytes+1))
	if err != nil {
		return "", refuse(errAppCatalogInvalid, "the bundle's %s can't be read", entry.Name)
	}
	if read > appPackageMaxBytes {
		return "", refuse(errAppCatalogInvalid, "the bundle's %s is over %d bytes", entry.Name, appPackageMaxBytes)
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// keepAppCatalogPackage keeps a bundle's package as its catalog's, a part at
// a time as it is read; one the catalog keeps already stays as it is.
func keepAppCatalogPackage(tx core.App, catalogID, digest string, entry *zip.File) error {
	held := 0
	if err := tx.DB().NewQuery(`SELECT COUNT(*) FROM {{leafen_app_catalog_packages}} WHERE [[catalog_id]] = {:catalog} AND [[sha256]] = {:digest}`).
		Bind(dbx.Params{"catalog": catalogID, "digest": digest}).Row(&held); err != nil || held > 0 {
		return err
	}
	opened, err := entry.Open()
	if err != nil {
		return refuse(errAppCatalogInvalid, "the bundle's %s can't be read", entry.Name)
	}
	defer opened.Close()
	read := sha256.New()
	buffer := make([]byte, appCatalogPackagePartBytes)
	source := io.LimitReader(opened, appPackageMaxBytes+1)
	for part := 0; ; part++ {
		count, readErr := io.ReadFull(source, buffer)
		if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
			return refuse(errAppCatalogInvalid, "the bundle's %s can't be read", entry.Name)
		}
		read.Write(buffer[:count])
		params := dbx.Params{"catalog": catalogID, "digest": digest, "part": part, "data": buffer[:count]}
		statement := `INSERT INTO {{leafen_app_catalog_package_parts}} ([[catalog_id]], [[sha256]], [[part]], [[data]])
			VALUES ({:catalog}, {:digest}, {:part}, {:data})`
		if part == 0 {
			statement = `INSERT INTO {{leafen_app_catalog_packages}} ([[catalog_id]], [[sha256]], [[data]]) VALUES ({:catalog}, {:digest}, {:data})`
		}
		if count > 0 || part == 0 {
			if _, err := tx.DB().NewQuery(statement).Bind(params).Execute(); err != nil {
				return err
			}
		}
		if readErr != nil {
			break
		}
	}
	// Read twice from the same bundle, it is the same file both times.
	if hex.EncodeToString(read.Sum(nil)) != digest {
		return refuse(errAppCatalogInvalid, "the bundle's %s can't be read", entry.Name)
	}
	return nil
}

// readAppCatalogFilePackage reads the package a file catalog keeps under its
// digest, its files spooled into spool, a part at a time as it is read: one
// part in memory at once, never a copy of the whole but for a package kept
// before, whole in its row. It is first read through for its digest: the file
// its catalog names, or none.
func readAppCatalogFilePackage(app core.App, catalogID, digest, spool string) (appPackage, error) {
	parts := &appCatalogPackageParts{app: app, params: dbx.Params{"catalog": catalogID, "digest": digest}, at: -1}
	size, err := parts.size()
	if err != nil {
		return appPackage{}, refusedUnlessStorage(fmt.Errorf("%w: the catalog's bundle didn't bring this app's package", errAppCatalogUnreachable), err)
	}
	if size > appPackageMaxBytes {
		return appPackage{}, appPackageFailure(errAppPackageTooLarge, fmt.Sprintf("a package is at most %d bytes", int64(appPackageMaxBytes)))
	}
	read := sha256.New()
	if _, err := io.Copy(read, io.NewSectionReader(parts, 0, size)); err != nil {
		return appPackage{}, err
	}
	if hex.EncodeToString(read.Sum(nil)) != digest {
		return appPackage{}, refuse(errAppCatalogInvalid, "the package isn't the file the catalog names")
	}
	archive, err := zip.NewReader(parts, size)
	if err != nil {
		return appPackage{}, appPackageFailure(errAppPackageInvalid, "the file isn't a zip archive")
	}
	return readAppPackageArchive(archive, spool)
}

// appCatalogPackageParts reads a kept package where it is asked, holding the
// one part it read last: the row's bytes are part 0, its parts follow.
type appCatalogPackageParts struct {
	app    core.App
	params dbx.Params
	// first is how many bytes the row holds.
	first int64
	at    int
	part  []byte
}

// size is the package's, its row's bytes and its parts'; sql.ErrNoRows
// where the catalog keeps no such package.
func (parts *appCatalogPackageParts) size() (int64, error) {
	var rest int64
	if err := parts.app.DB().NewQuery(`SELECT LENGTH([[data]]) FROM {{leafen_app_catalog_packages}}
		WHERE [[catalog_id]] = {:catalog} AND [[sha256]] = {:digest}`).Bind(parts.params).Row(&parts.first); err != nil {
		return 0, err
	}
	err := parts.app.DB().NewQuery(`SELECT COALESCE(SUM(LENGTH([[data]])), 0) FROM {{leafen_app_catalog_package_parts}}
		WHERE [[catalog_id]] = {:catalog} AND [[sha256]] = {:digest}`).Bind(parts.params).Row(&rest)
	return parts.first + rest, err
}

func (parts *appCatalogPackageParts) ReadAt(data []byte, offset int64) (int, error) {
	read := 0
	for read < len(data) {
		at := offset + int64(read)
		part, within := 0, at
		if at >= parts.first {
			part, within = 1+int((at-parts.first)/appCatalogPackagePartBytes), (at-parts.first)%appCatalogPackagePartBytes
		}
		if part != parts.at {
			if err := parts.load(part); errors.Is(err, sql.ErrNoRows) {
				return read, io.EOF
			} else if err != nil {
				return read, err
			}
		}
		if within >= int64(len(parts.part)) {
			return read, io.EOF
		}
		read += copy(data[read:], parts.part[within:])
	}
	return read, nil
}

func (parts *appCatalogPackageParts) load(part int) error {
	parts.at, parts.part = -1, nil
	query := parts.app.DB().NewQuery(`SELECT [[data]] FROM {{leafen_app_catalog_packages}}
		WHERE [[catalog_id]] = {:catalog} AND [[sha256]] = {:digest}`).Bind(parts.params)
	if part > 0 {
		query = parts.app.DB().NewQuery(`SELECT [[data]] FROM {{leafen_app_catalog_package_parts}}
			WHERE [[catalog_id]] = {:catalog} AND [[sha256]] = {:digest} AND [[part]] = {:part}`).
			Bind(dbx.Params{"catalog": parts.params["catalog"], "digest": parts.params["digest"], "part": part})
	}
	if err := query.Row(&parts.part); err != nil {
		return err
	}
	parts.at = part
	return nil
}
