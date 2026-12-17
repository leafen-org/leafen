//go:build !leafen_noapps

package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
)

// The files of kept apps that the file storage lacks, put back. A server
// restored from the continuous replica, or a standby that took over, may
// have an app's rows without some of its files: the replica sends the apps'
// files last, as they can be had again, and one cut off keeps the rest. A
// built-in app's files are in the executable, and a catalog's app is fetched
// from its catalog again while the catalog still offers that version. An
// app's file asked for before its turn is put back at once
// (readAppPackageFileBack). One that nothing here holds — an app uploaded by
// hand, a version its catalog no longer offers — comes from the server that
// was taken over, if it runs (replica_left_behind.go), or from its package
// read again (storeAppPackage); administrators hear of an installed one still
// without its files after a while.

// appFilesBackTries are the waits before each try: at the start, then again,
// as a catalog may not have answered and the other server may still send
// some. From the second on, what is still missing is told.
var appFilesBackTries = []time.Duration{0, 10 * time.Minute, time.Hour}

func init() {
	putBackAppPackageFile = putBackBuiltinAppFile
}

// startAppFilesBack looks, behind the server, for files the kept apps lack.
func startAppFilesBack(app core.App, background *appPlatformBackground) {
	background.run(func(ctx context.Context) {
		for try, wait := range appFilesBackTries {
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			left, err := putBackAppFiles(ctx, app)
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				app.Logger().Warn("leafen app files: couldn't put back every file an app lacks; trying again later", "error", err)
			} else if len(left) == 0 {
				return
			}
			if try > 0 {
				tellAppFilesMissing(app, left)
			}
		}
	})
}

// appFileMissing is a kept app's file the file storage lacks, or holds cut
// short.
type appFileMissing struct {
	PackageHash string `db:"package_hash"`
	Path        string `db:"path"`
	Size        int64  `db:"size"`
	SHA256      string `db:"sha256"`
	AppID       string `db:"app_id"`
	Trust       string `db:"trust"`
	CatalogID   string `db:"catalog_id"`
}

// appFilesMissing compares what the kept apps' rows name with one listing of
// what the file storage holds.
func appFilesMissing(ctx context.Context, app core.App) ([]appFileMissing, error) {
	named := []appFileMissing{}
	// A row that holds the bytes itself needs no file (inRow).
	if err := app.DB().NewQuery(`SELECT [[files.package_hash]], [[files.path]], [[files.size]], [[files.sha256]],
			[[packages.app_id]], [[packages.trust]], COALESCE([[packages.catalog_id]], '') AS [[catalog_id]]
		FROM {{leafen_app_package_files}} AS [[files]]
		JOIN {{leafen_app_packages}} AS [[packages]] ON [[packages.hash]] = [[files.package_hash]]
		WHERE LENGTH([[files.data]]) <> [[files.size]]`).All(&named); err != nil || len(named) == 0 {
		return nil, err
	}
	kept, err := listStoredFiles(ctx, app, appPackageFileStorePrefix)
	if err != nil {
		return nil, err
	}
	sizes := make(map[string]int64, len(kept))
	for _, file := range kept {
		sizes[file.Key] = file.Size
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	defer fsys.Close()
	fsys.SetContext(ctx)
	missing := []appFileMissing{}
	for _, file := range named {
		key := appPackageFileKey(file.SHA256)
		if size, there := sizes[key]; there && size == file.Size {
			continue
		}
		// One the listing doesn't show is asked for by itself: the folder may
		// be a link, which a listing doesn't go into.
		kept, err := fsys.Attributes(key)
		if err != nil && !errors.Is(err, filesystem.ErrNotFound) {
			return nil, err
		}
		if err != nil || kept.Size != file.Size {
			missing = append(missing, file)
		}
	}
	return missing, nil
}

// putBackAppFiles puts back what it can of the files kept apps lack,
// stepping aside for people's requests (requests_first.go), and answers the
// ones still missing.
func putBackAppFiles(ctx context.Context, app core.App) ([]appFileMissing, error) {
	// Files on a disk that isn't there aren't lacking: put back, they would
	// fill the empty folder it left (stored_files_disk.go).
	if err := requireStoredFilesThere(app); err != nil {
		return nil, err
	}
	missing, err := appFilesMissing(ctx, app)
	if err != nil || len(missing) == 0 {
		return nil, err
	}
	source := requestYieldingFS{ctx: ctx, source: appBuiltinSourceNow()}
	folders, err := appBuiltinFolders(source)
	if err != nil {
		return missing, err
	}
	var failure error
	left, back := []appFileMissing{}, 0
	for _, file := range missing {
		if err := ctx.Err(); err != nil {
			return missing, err
		}
		err := putBackAppFileFrom(ctx, app, source, folders, file)
		switch {
		case err == nil:
			back++
		case errors.Is(err, fs.ErrNotExist):
			left = append(left, file)
		default:
			left, failure = append(left, file), errors.Join(failure, err)
		}
	}
	if len(left) > 0 {
		failure = errors.Join(failure, fetchMissingAppPackages(ctx, app, left))
		still, err := appFilesMissing(ctx, app)
		if err != nil {
			return left, errors.Join(failure, err)
		}
		back, left = back+len(left)-len(still), still
	}
	if back > 0 {
		app.Logger().Info("leafen app files: put back files an app lacked", "files", back, "still missing", len(left))
	}
	return left, failure
}

// appBuiltinFolders names each built-in app's folder by the app's ID.
func appBuiltinFolders(source fs.FS) (map[string]string, error) {
	listed, err := readAppBuiltinList(source)
	if err != nil {
		return nil, err
	}
	folders := make(map[string]string, len(listed))
	for _, builtin := range listed {
		raw, err := fs.ReadFile(source, builtin.Folder+"/"+appManifestFile)
		if err != nil {
			return nil, err
		}
		manifest := struct {
			ID string `json:"id"`
		}{}
		if err := json.Unmarshal(raw, &manifest); err != nil {
			return nil, err
		}
		folders[manifest.ID] = builtin.Folder
	}
	return folders, nil
}

// putBackAppFileFrom writes one file from the executable, where it holds the
// very bytes: fs.ErrNotExist for one it doesn't.
func putBackAppFileFrom(ctx context.Context, app core.App, source fs.FS, folders map[string]string, file appFileMissing) error {
	folder, ok := folders[file.AppID]
	if !ok {
		return fs.ErrNotExist
	}
	name := folder + "/" + file.Path
	content, err := source.Open(name)
	if err != nil {
		return errors.Join(fs.ErrNotExist, err)
	}
	digest := sha256.New()
	_, readErr := io.Copy(digest, content)
	if err := errors.Join(readErr, content.Close()); err != nil {
		return err
	}
	if hex.EncodeToString(digest.Sum(nil)) != file.SHA256 {
		// Another version's file.
		return fs.ErrNotExist
	}
	// One cut short gives way.
	fsys, err := app.NewFilesystem()
	if err != nil {
		return err
	}
	defer fsys.Close()
	fsys.SetContext(ctx)
	key := appPackageFileKey(file.SHA256)
	if kept, err := fsys.Attributes(key); err == nil && kept.Size != file.Size {
		if err := fsys.Delete(key); err != nil {
			return err
		}
	}
	return keepAppPackageFiles(ctx, app, []appPackageFile{{Path: file.Path, Size: file.Size, SHA256: file.SHA256, Source: source, SourceName: name}})
}

// putBackBuiltinAppFile puts back the one file a person waits for.
func putBackBuiltinAppFile(app core.App, digest string) error {
	file := appFileMissing{}
	if err := app.DB().NewQuery(`SELECT [[files.package_hash]], [[files.path]], [[files.size]], [[files.sha256]], [[packages.app_id]]
		FROM {{leafen_app_package_files}} AS [[files]]
		JOIN {{leafen_app_packages}} AS [[packages]] ON [[packages.hash]] = [[files.package_hash]]
		WHERE [[files.sha256]] = {:digest} ORDER BY [[packages.trust]] = 'builtin' DESC LIMIT 1`).
		Bind(dbx.Params{"digest": digest}).One(&file); err != nil {
		return err
	}
	source := appBuiltinSourceNow()
	folders, err := appBuiltinFolders(source)
	if err != nil {
		return err
	}
	return putBackAppFileFrom(context.Background(), app, source, folders, file)
}

// fetchMissingAppPackages fetches again, from their catalogs, the packages
// files are missing of, where a catalog still offers that very version.
func fetchMissingAppPackages(ctx context.Context, app core.App, missing []appFileMissing) error {
	var failure error
	asked := map[string]bool{}
	for _, file := range missing {
		if file.CatalogID == "" || asked[file.PackageHash] || ctx.Err() != nil {
			continue
		}
		asked[file.PackageHash] = true
		catalog, err := loadAppCatalog(app, file.CatalogID)
		if err != nil {
			failure = errors.Join(failure, err)
			continue
		}
		index, ok := readAppCatalogIndex(catalog)
		offered := false
		for _, entry := range index.Apps {
			offered = offered || (entry.ID == file.AppID && entry.Package.PackageHash == file.PackageHash)
		}
		if !ok || !offered {
			continue
		}
		if _, err := fetchAppCatalogPackage(ctx, app, file.CatalogID, file.AppID, ""); err != nil {
			failure = errors.Join(failure, err)
		}
	}
	return failure
}

// tellAppFilesMissing tells the administrators, once for each version, of
// the installed apps whose files nothing here could put back.
func tellAppFilesMissing(app core.App, missing []appFileMissing) {
	packages := map[string]bool{}
	for _, file := range missing {
		packages[file.PackageHash] = true
	}
	installs, err := loadAppInstalls(app, "[[removed_at]] = 0", dbx.Params{})
	// dropped read: the notice only; unread, the next try or the next start tells it
	if err != nil {
		return
	}
	for _, install := range installs {
		if !packages[install.PackageHash] {
			continue
		}
		notice := "app-files-missing:" + install.ID + ":" + install.PackageHash
		app.Logger().Warn("leafen app files: an installed app lacks files on this server", "app", install.AppID, "package", install.PackageHash)
		warnAppNotice(app, install, notice, notifyAppAdministrators(app, install, notice, map[string]string{
			"en": "Some of this app’s files aren’t on this server, so it may not open. Install the app again from its catalog or its package file: its settings and data stay.",
			"ko": "이 앱의 파일 일부가 이 서버에 없어 앱이 열리지 않을 수 있습니다. 카탈로그나 앱 파일로 다시 설치하세요. 설정과 데이터는 그대로 남습니다.",
		}))
	}
}
