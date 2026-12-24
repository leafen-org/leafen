package drive

import (
	"context"
	"io"

	"leafen.org/leafen/internal/appfiles"
	v3 "leafen.org/leafen/internal/drive/v3"
)

// The files of an app's a mail of the app's takes along (v3's place_mail.go).

// MailFile is a file for a mail a run of an app asks for.
func (service *Service) MailFile(ctx context.Context, run appfiles.Run, fileID string, to appfiles.MailTo) (appfiles.Mailed, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return appfiles.Mailed{}, err
	}
	defer done()
	found, err := service.api.MailFile(ctx, AppRunOf(run), fileID, v3.MailTo(to))
	return appfiles.Mailed{ID: found.ID, Name: found.Name, Type: found.MimeType, Version: found.Version, Size: found.Size}, whyNot(err)
}

// OpenMailFile opens one's content as the mail goes.
func (service *Service) OpenMailFile(ctx context.Context, appID string, file appfiles.Mailed, to appfiles.MailTo) (io.ReadCloser, error) {
	done, err := service.asked(ctx)
	if err != nil {
		return nil, err
	}
	defer done()
	content, err := service.api.OpenMailFile(ctx, appID, v3.Mailed{ID: file.ID, Version: file.Version}, v3.MailTo(to))
	return content, whyNot(err)
}
