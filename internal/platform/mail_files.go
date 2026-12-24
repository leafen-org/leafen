package platform

import (
	"context"
	"errors"
	"io"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/appfiles"
	"leafen.org/leafen/internal/delivery"
)

// The files a mail takes along: the app's own, which the drive keeps
// (app_files.go) and says of each whether it is there for the run and may go
// to whom the mail is for. A mail waits with their names alone. They are read
// as it goes, in the server's memory, and no copy of them is kept for it: what
// goes is the content each had as the mail was asked for. One the app put in
// the trash meanwhile goes along; one deleted for good has the mail not go, as
// its words speak of what it would lack.

// mailFilesStand are the files a run asks a mail to take along, or why one of
// them can't go: it isn't there, a rule keeps it from whom the mail is for,
// or together they are too large.
func (service *Service) mailFilesStand(ctx context.Context, run performance, to appfiles.MailTo, files []string) ([]appfiles.Mailed, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if err := service.doorOpen(ctx, run.app, "files"); err != nil {
		return nil, err
	}
	asks := run.driveRun(actor(run.app, "en").Name).files()
	stand, size := []appfiles.Mailed{}, int64(0)
	for _, id := range files {
		file, err := service.drive.Files.MailFile(ctx, asks, id, to)
		if err != nil {
			return nil, mailFileNo(err)
		}
		// As from the app's screen (file_save_names.go): a company's mail sends out nothing that runs as it is opened.
		if runs(appfiles.File{Name: file.Name, Type: file.Type}) {
			return nil, saysNo(reasonRequest, "a mail takes no file along that runs as it is opened — a program, an office file with macros, a page or a drawing with scripts: %s", file.Name)
		}
		if size += file.Size; size > maxMailFileBytes {
			return nil, saysNo(reasonSize, "a mail's files are at most %d MB together", maxMailFileBytes>>20)
		}
		stand = append(stand, file)
	}
	if service.checks.MayLeave == nil {
		return stand, nil
	}
	// The organization's data rules read them before any of it leaves.
	for _, file := range stand {
		content, err := service.mailFileRead(ctx, asks.AppID, file, to)
		if err != nil {
			return nil, mailFileNo(err)
		}
		if err := service.mayLeave(ctx, asks.Person, account.Leaving{Texts: []string{file.Name}, ContentType: file.Type, Body: content}); err != nil {
			return nil, err
		}
	}
	return stand, nil
}

// mailFileRead is a file's whole content as the mail was asked to take it.
func (service *Service) mailFileRead(ctx context.Context, appID string, file appfiles.Mailed, to appfiles.MailTo) ([]byte, error) {
	content, err := service.drive.Files.OpenMailFile(ctx, appID, file, to)
	if err != nil {
		return nil, err
	}
	defer content.Close()
	read := make([]byte, file.Size)
	if _, err := io.ReadFull(content, read); err != nil {
		return nil, err
	}
	return read, nil
}

// mailFiles reads the files a mail takes along as it goes. why says it doesn't
// go; err, that they couldn't be read just now.
func (service *Service) mailFiles(ctx context.Context, app *installed, to appfiles.MailTo, files []appfiles.Mailed) (read []delivery.MailFile, why string, err error) {
	for _, file := range files {
		content, err := service.mailFileRead(ctx, actorID(app.manifest.ID), file, to)
		switch {
		case errors.Is(err, appfiles.ErrGone):
			return nil, "file_gone", nil
		case errors.Is(err, appfiles.ErrKept):
			return nil, "file_kept", nil
		case errors.Is(err, appfiles.ErrOff):
			return nil, "files_off", nil
		case err != nil:
			return nil, "", err
		}
		read = append(read, delivery.MailFile{Name: file.Name, Type: file.Type, Data: content})
	}
	return read, "", nil
}

// mailFileNo is why the drive doesn't give a mail a file, as the app is told.
func mailFileNo(err error) error {
	switch {
	case errors.Is(err, appfiles.ErrGone):
		return saysNo(reasonGone, "a file the mail would take along isn't there: files are the IDs of the app's own")
	case errors.Is(err, appfiles.ErrKept):
		return saysNo(reasonNotApproved, "a file may not leave with this mail: a data protection rule, or its own setting, keeps it from being downloaded")
	case errors.Is(err, appfiles.ErrOff):
		return saysNo(reasonNotSet, "the server keeps no files for apps now")
	}
	return err
}
