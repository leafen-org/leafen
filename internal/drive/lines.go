package drive

import (
	"context"
	"io/fs"
	"regexp"
	"strconv"
	"strings"

	driveweb "leafen.org/leafen/drive-web"
	officeweb "leafen.org/leafen/office-web"
)

// Line is the drive's line among the server's services on the server's
// page, or the office's: where "Open" goes, its mark, how many people use it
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
	return []Line{{ID: Name, Path: "/drive/home", Icon: mark(driveweb.Dist()), People: people, StorageBytes: bytes}}
}

// officeKinds are the kinds of file the office's editors open.
var officeKinds = []any{
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation",
	"application/x-hwp", "application/hwp+zip", "application/haansofthwp", "application/vnd.hancom.hwp", "application/vnd.hancom.hwpx",
}

// OfficeLines are the office's line, as the drive's (Lines): its people are
// the drive's, who open its files in it, and its bytes those of the drive's
// Word, Excel, PowerPoint and Hangul files out of the trash, the office's
// documents, which the drive's line counts among all its files too.
func (service *Service) OfficeLines(ctx context.Context, userID string) []Line {
	service.mu.RLock()
	data := service.data
	service.mu.RUnlock()
	if data == nil {
		return nil
	}
	var people, bytes int64
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(officeKinds)), ", ")
	if err := data.DB().QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM members WHERE left_time IS NULL),
		(SELECT COALESCE(SUM(size), 0) FROM files WHERE trashed = 0 AND mime_type IN (`+marks+`))`, officeKinds...).Scan(&people, &bytes); err != nil {
		return nil
	}
	return []Line{{ID: "office", Path: "/office/", Icon: mark(officeweb.Dist()), People: people, StorageBytes: bytes}}
}

// markLink is a picture of the drive's as its page names it: the build
// names each picture by its bytes, so the address is read from the build.
var markLink = regexp.MustCompile(`<link\b[^>]*\brel="icon"[^>]*>`)
var markAddress = regexp.MustCompile(`\bhref="([^"]+)"`)
var markSize = regexp.MustCompile(`\bsizes="(\d+)x`)

// mark is the address of the drive's picture in its web build, the largest
// its page names, which stays sharp where the server's page draws it on a
// screen of twice the pixels; "" when the server holds no build.
func mark(dist fs.FS) string {
	if dist == nil {
		return ""
	}
	page, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return ""
	}
	found, largest := "", -1
	for _, link := range markLink.FindAll(page, -1) {
		address := markAddress.FindSubmatch(link)
		if address == nil {
			continue
		}
		size := 0
		if named := markSize.FindSubmatch(link); named != nil {
			size, _ = strconv.Atoi(string(named[1]))
		}
		if size > largest {
			found, largest = string(address[1]), size
		}
	}
	return found
}
