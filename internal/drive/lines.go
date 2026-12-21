package drive

import (
	"context"
)

// Line is the drive's line among the server's services on the server's
// page, or the office's: where "Open" goes, its mark — the services' shared
// icon at the size the pages' and the messenger's lines have —, how many use it
// and the bytes their files take. The server's entry hands it on as the
// page's own (app.ServiceLine), and the server names it as it names the
// service (app.Service's Names). The office is a service of the server's as
// the drive is (OfficeLines), on the drive's file and people.
type Line struct {
	ID, Name, Path, Icon string
	People, StorageBytes int64
}

// Lines are the drive's lines for an administrator (userID): one, while its
// file is open; none while it is under maintenance or the server hasn't
// opened it. The drive gives none at all while it is off: the server asks
// only a service that answers.
//
// Its people are the drive's members — each person who has opened it and
// still has an account — and its bytes what they and the shared drives keep,
// as about.get and the storage limits read them (usage, kept as files
// change): a row a person or shared drive, never a row a file.
func (service *Service) Lines(ctx context.Context, userID string) []Line {
	service.mu.RLock()
	data := service.data
	service.mu.RUnlock()
	if data == nil {
		return nil
	}
	var people, bytes int64
	if err := data.DB().QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM members WHERE left_time IS NULL), (SELECT COALESCE(SUM(bytes), 0) FROM usage)`).
		Scan(&people, &bytes); err != nil {
		return nil
	}
	return []Line{{ID: Name, Path: "/drive/home", Icon: "/service-icons/drive-64.png", People: people, StorageBytes: bytes}}
}

// OfficeLines are the office's line, as the drive's (Lines): its people are
// the drive's, who open its files in it, and its bytes those of the drive's
// Word, Excel, PowerPoint and Hangul files out of the trash, the office's
// documents, which the drive's line counts among all its files too. Those
// are kept as files change (office_usage), as the drive's own: one row,
// never a row a file.
func (service *Service) OfficeLines(ctx context.Context, userID string) []Line {
	service.mu.RLock()
	data := service.data
	service.mu.RUnlock()
	if data == nil {
		return nil
	}
	var people, bytes int64
	if err := data.DB().QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM members WHERE left_time IS NULL), (SELECT COALESCE(SUM(bytes), 0) FROM office_usage)`).
		Scan(&people, &bytes); err != nil {
		return nil
	}
	return []Line{{ID: "office", Path: "/office/", Icon: "/service-icons/office-64.png", People: people, StorageBytes: bytes}}
}
