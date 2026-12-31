package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem/blob"
)

// An app's files are kept in the server's file storage by their SHA-256, as
// people's files are, so a package of up to two gigabytes never sits in the
// database or whole in memory; its
// file rows keep the path, size, fingerprint and type. Packages kept before
// hold their bytes in the row, which is read as before. The administrator may
// set a lower limit on a package's size than the most Leafen takes.

const appPackageFileStorePrefix = "leafen_app_files/"

// appPackageLimit is the largest package this server takes now.
func appPackageLimit(app core.App) int64 {
	settings, err := loadAppPlatformSettings(app)
	// dropped read: unread, the server's own largest package is the limit — still a limit
	if err != nil || settings.MaxPackageBytes <= 0 || settings.MaxPackageBytes > appPackageMaxBytes {
		return appPackageMaxBytes
	}
	return settings.MaxPackageBytes
}

func appPackageFileKey(sha string) string {
	return appPackageFileStorePrefix + sha
}

// keepAppPackageFiles puts a package's files into the file storage, those
// not kept already, from memory, from where they were spooled or from the
// executable that holds them: written once, never copied on the way, and
// handed to the disk a window at a time (stored_file_write_pace.go). Once
// ctx ends it goes no further, and the file it was writing isn't kept: the
// storage writes under ctx, as it keeps what it was given of a file whose
// reading failed unless its own context ended, and a file cut short under
// its fingerprint would be taken as kept from then on.
func keepAppPackageFiles(ctx context.Context, app core.App, files []appPackageFile) error {
	fsys, err := app.NewFilesystem()
	if err != nil {
		return err
	}
	defer fsys.Close()
	fsys.SetContext(ctx)
	for _, file := range files {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := keepAppPackageFile(ctx, app, fsys, file); err != nil {
			return err
		}
	}
	return nil
}

// keepAppPackageFile puts one of them into the storage, once however many
// ask for it at the same time (stored_file_turns.go). One kept cut short is
// written over.
func keepAppPackageFile(ctx context.Context, app core.App, fsys *filesystem.System, file appPackageFile) error {
	key := appPackageFileKey(file.SHA256)
	giveBack, err := takeStoredFileTurn(ctx, key)
	if err != nil {
		return err
	}
	defer giveBack()
	if kept, err := fsys.Attributes(key); err == nil && kept.Size == file.Size {
		return nil
	} else if err != nil && !errors.Is(err, filesystem.ErrNotFound) {
		return err
	}
	if file.SpoolPath != "" {
		spooled, err := filesystem.NewFileFromPath(file.SpoolPath)
		if err != nil {
			return err
		}
		return fsys.UploadFile(pacedStoredFile(app, spooled), key)
	}
	if file.Source != nil {
		held := &filesystem.File{Reader: appSourceFileReader{source: file.Source, name: file.SourceName}, OriginalName: path.Base(file.Path), Size: file.Size}
		return fsys.UploadFile(pacedStoredFile(app, held), key)
	}
	return fsys.Upload(file.Data, key)
}

// appSourceFileReader reads a file of an fs.FS for the file storage, which
// looks at its start for its type and then goes back to read it whole.
type appSourceFileReader struct {
	source fs.FS
	name   string
}

func (reader appSourceFileReader) Open() (io.ReadSeekCloser, error) {
	file, err := reader.source.Open(reader.name)
	if err != nil {
		return nil, err
	}
	if seekable, ok := file.(io.ReadSeekCloser); ok {
		return seekable, nil
	}
	_ = file.Close()
	return nil, fmt.Errorf("%s can't be read from its start again: %w", reader.name, errors.ErrUnsupported)
}

// storedAppPackageFile is a kept file's row: its bytes when the row holds
// them, or where the file storage keeps them.
type storedAppPackageFile struct {
	ContentType string `db:"content_type"`
	Size        int64  `db:"size"`
	SHA256      string `db:"sha256"`
	Data        []byte `db:"data"`
}

func findAppPackageFile(app core.App, packageHash, path string) (storedAppPackageFile, error) {
	file := storedAppPackageFile{}
	err := app.DB().NewQuery(`SELECT [[content_type]], [[size]], [[sha256]], [[data]] FROM {{leafen_app_package_files}}
		WHERE [[package_hash]] = {:hash} AND [[path]] = {:path}`).Bind(dbx.Params{"hash": packageHash, "path": path}).One(&file)
	return file, err
}

// inRow reports whether the row itself holds the file's bytes.
func (file storedAppPackageFile) inRow() bool {
	return int64(len(file.Data)) == file.Size
}

// loadAppPackageFile reads a kept file whole, for the files Leafen itself
// reads: data/, workers' modules, the icon.
func loadAppPackageFile(app core.App, packageHash, path string) ([]byte, error) {
	file, err := findAppPackageFile(app, packageHash, path)
	if err != nil || file.inRow() {
		return file.Data, err
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, err
	}
	defer fsys.Close()
	reader, err := readAppPackageFileBack(app, fsys, file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, file.Size+1))
	if err == nil && int64(len(data)) != file.Size {
		err = errors.New("the app file in storage isn't the size kept for it")
	}
	return data, err
}

// openAppPackageFile opens a kept file from the file storage to serve it;
// the caller closes both. It answers sql.ErrNoRows for a file the row holds.
func openAppPackageFile(app core.App, file storedAppPackageFile) (*filesystem.System, io.ReadSeekCloser, error) {
	if file.inRow() {
		return nil, nil, sql.ErrNoRows
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, nil, err
	}
	reader, err := readAppPackageFileBack(app, fsys, file)
	if err != nil {
		_ = fsys.Close()
		return nil, nil, err
	}
	return fsys, reader, nil
}

// putBackAppPackageFile puts a file the storage lacks back from the
// executable, where it holds it (app_platform_files_back.go); nil in a build
// without apps.
var putBackAppPackageFile func(app core.App, digest string) error

// readAppPackageFileBack opens a kept file, put back first where the storage
// lacks it.
func readAppPackageFileBack(app core.App, fsys *filesystem.System, file storedAppPackageFile) (*blob.Reader, error) {
	key := appPackageFileKey(file.SHA256)
	reader, err := fsys.GetReader(key)
	if !errors.Is(err, filesystem.ErrNotFound) || putBackAppPackageFile == nil {
		return reader, err
	}
	if backErr := putBackAppPackageFile(app, file.SHA256); backErr != nil {
		return nil, err
	}
	return fsys.GetReader(key)
}
