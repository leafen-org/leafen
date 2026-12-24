package appfiles

import (
	"context"
	"io"
)

// MailTo is whom a mail an app sends goes to: a person here, or an address,
// which is someone outside the organization whoever reads it.
type MailTo struct{ UserID, Address string }

// Mailed is one of an app's files as a mail takes it along. Version is its
// content as it stood when the mail was asked for, which is what goes: an app
// that writes one file over for each person it mails sends none of them
// another's.
type Mailed struct {
	ID, Name, Type, Version string
	Size                    int64
}

// Mailer is the drive as the platform asks it for the files a mail takes
// along: one whom the mail goes to couldn't download were it shared with them,
// by its own setting or a data protection rule, is ErrKept.
type Mailer interface {
	// MailFile is a file for a mail a run asks for, there for the run and not
	// in the trash. A run of someone with no account sends none.
	MailFile(ctx context.Context, run Run, fileID string, to MailTo) (Mailed, error)
	// OpenMailFile opens the content MailFile named as the mail goes, for as
	// long as the app has the file, in the trash too: an app that made it for
	// the mail may put it there once it asked.
	OpenMailFile(ctx context.Context, appID string, file Mailed, to MailTo) (io.ReadCloser, error)
}
