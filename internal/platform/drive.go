package platform

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// An app opens files of a person's in the drive (the manifest's drive, in the
// shape of the Drive API's UI integration): the drive offers it in a file's
// "Open with" for the kinds it names and under New for those it makes, and
// opens it at its drive page with that integration's state — {"ids": [<file>],
// "action": "open", "userId": <person>} or {"action": "create", "folderId":
// <folder>, "userId": <person>, "mimeType": <one it makes>} —, which the frame
// gives its screen (platform-web). The app reads and writes the file through
// the drive's API as the person, as anything it does there: it asks to use the
// drive (uses), and the person lets it on its frame. The drive learns of the
// apps by DriveApps, which the program hands it.

// drivePart is how an app opens files in the drive.
type drivePart struct {
	// Open is the app's page a file opens at, a file under ui/.
	Open string `json:"open"`
	// The kinds of file it opens, by MIME type and by extension: those it
	// is made for (primary), and those it opens too (secondary).
	PrimaryMimeTypes        []string `json:"primaryMimeTypes,omitempty"`
	SecondaryMimeTypes      []string `json:"secondaryMimeTypes,omitempty"`
	PrimaryFileExtensions   []string `json:"primaryFileExtensions,omitempty"`
	SecondaryFileExtensions []string `json:"secondaryFileExtensions,omitempty"`
	// Makes are the new files a person makes with it from the drive's New.
	Makes []driveMake `json:"makes,omitempty"`
	// SharedDrives says it opens files in shared drives too.
	SharedDrives bool `json:"sharedDrives,omitempty"`
}

// driveMake is a kind of new file an app makes.
type driveMake struct {
	Key           string            `json:"key"`
	Name          map[string]string `json:"name"`
	MimeType      string            `json:"mimeType"`
	FileExtension string            `json:"fileExtension,omitempty"`
}

const (
	// maxDescription is how long an app's line on what it is for may be.
	maxDescription = 200
	maxDriveKinds  = 50
	maxDriveMakes  = 10
)

var (
	mimeTypePattern      = regexp.MustCompile(`^[a-z0-9][a-z0-9!#$&^_.+-]{0,126}/[a-z0-9][a-z0-9!#$&^_.+-]{0,126}$`)
	fileExtensionPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,19}$`)
)

// checkDrive holds how an app opens files in the drive to the rules.
func (manifest Manifest) checkDrive(files map[string][]byte) error {
	drive := manifest.Drive
	if drive == nil {
		return nil
	}
	if !strings.HasPrefix(drive.Open, "ui/") || files[drive.Open] == nil {
		return errors.New("drive.open must name a file under ui/ in the package")
	}
	switch may := manifest.Uses.Services[driveService]; {
	case may == "":
		return errors.New(`drive needs uses.drive: an app that opens a person's files reads them as the person`)
	case len(drive.Makes) > 0 && may != account.AppChanges:
		return errors.New(`drive.makes needs uses.drive "change": a new file is made as the person`)
	}
	kinds := map[string][]string{"primaryMimeTypes": drive.PrimaryMimeTypes, "secondaryMimeTypes": drive.SecondaryMimeTypes,
		"primaryFileExtensions": drive.PrimaryFileExtensions, "secondaryFileExtensions": drive.SecondaryFileExtensions}
	named := len(drive.Makes)
	for field, given := range kinds {
		pattern, what := mimeTypePattern, "lowercase MIME types, such as application/pdf"
		if strings.HasSuffix(field, "FileExtensions") {
			pattern, what = fileExtensionPattern, "lowercase extensions without the dot, such as pdf"
		}
		if len(given) > maxDriveKinds || slices.ContainsFunc(given, func(each string) bool { return !pattern.MatchString(each) }) ||
			len(slices.Compact(slices.Sorted(slices.Values(given)))) != len(given) {
			return fmt.Errorf("drive.%s must be at most %d %s, each given once", field, maxDriveKinds, what)
		}
		named += len(given)
	}
	if named == 0 {
		return errors.New("drive must name the kinds of file the app opens, or the new files it makes")
	}
	if len(drive.Makes) > maxDriveMakes {
		return fmt.Errorf("drive.makes may name at most %d kinds of new file", maxDriveMakes)
	}
	for index, each := range drive.Makes {
		where := "drive.makes " + each.Key
		if !actionPattern.MatchString(each.Key) ||
			slices.ContainsFunc(drive.Makes[:index], func(other driveMake) bool { return other.Key == each.Key }) {
			return fmt.Errorf("%s must have a lowercase key, given once", where)
		}
		if err := checkNames(where, each.Name); err != nil {
			return err
		}
		if !mimeTypePattern.MatchString(each.MimeType) || each.FileExtension != "" && !fileExtensionPattern.MatchString(each.FileExtension) {
			return fmt.Errorf("%s must give a lowercase MIME type, and an extension without the dot if any", where)
		}
	}
	return nil
}

// driveService is the drive among the services an app uses.
const driveService = "drive"

// DriveApp is an installed app as the drive offers it to a person.
type DriveApp struct {
	// ID names the app as the server knows it by what people let it do
	// (account.App's ID): the drive knows an app's requests by it.
	ID string
	// Name and Description, its line on what it is for ("" for none), are
	// in the language of the person it is listed for; Icon is the address
	// of its icon for them.
	Slug, Name, Description, Icon string
	// Open is the address of its drive page, which the drive opens with
	// ?state= and the state after it; "" for an app that opens no file.
	Open                                           string
	PrimaryMimeTypes, SecondaryMimeTypes           []string
	PrimaryFileExtensions, SecondaryFileExtensions []string
	Makes                                          []DriveAppMake
	SharedDrives                                   bool
	// May is what it asks to do in the drive, "" for nothing.
	May account.AppMay
	// Allowed says the person let it use the drive as it asks.
	Allowed bool
}

// DriveAppMake is a kind of new file an app makes, named in the person's language.
type DriveAppMake struct {
	Key, Name, MimeType, FileExtension string
}

// DriveAddress is where the frame draws an app's drive page.
func driveAddress(slug string) string { return Prefix + slug + "/_/drive" }

// DriveApps are the installed apps the drive offers: for a person, those
// they may use that open files in it; with all, every installed app that
// opens files in it or uses it, as the drive's administrator lists them,
// named in that person's language. The platform off, there are none.
func (service *Service) DriveApps(ctx context.Context, userID string, all bool) ([]DriveApp, error) {
	if !service.Answers(ctx) {
		return nil, nil
	}
	language, usable, apps := service.language(ctx, userID), service.usable(ctx, userID), []DriveApp{}
	for _, app := range service.installedApps() {
		drive, may := app.manifest.Drive, app.manifest.Uses.Services[driveService]
		if drive == nil && (!all || may == "") || !all && (!app.runs() || !usable(app)) {
			continue
		}
		held, err := service.allowed(ctx, app, userID)
		if err != nil {
			return nil, err
		}
		listed := DriveApp{ID: actorID(app.manifest.ID), Slug: app.manifest.Slug, Name: app.manifest.NameIn(language),
			Description: nameIn(app.manifest.Description, language),
			Icon:        service.screenAddress(app.manifest.Slug, userID, app.manifest.Icon), May: may,
			Allowed: may != "" && held.Covers(account.AppAccess{driveService: may})}
		if drive != nil {
			listed.Open, listed.SharedDrives = driveAddress(app.manifest.Slug), drive.SharedDrives
			listed.PrimaryMimeTypes, listed.SecondaryMimeTypes = slices.Clone(drive.PrimaryMimeTypes), slices.Clone(drive.SecondaryMimeTypes)
			listed.PrimaryFileExtensions = slices.Clone(drive.PrimaryFileExtensions)
			listed.SecondaryFileExtensions = slices.Clone(drive.SecondaryFileExtensions)
			for _, each := range drive.Makes {
				listed.Makes = append(listed.Makes, DriveAppMake{Key: each.Key, Name: nameIn(each.Name, language),
					MimeType: each.MimeType, FileExtension: each.FileExtension})
			}
		}
		apps = append(apps, listed)
	}
	return apps, nil
}
