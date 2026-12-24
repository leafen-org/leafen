package app

import (
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
)

// A WebDAV listing (PROPFIND) answers each path it names by an href that a
// server may write as a path from its root (Apache's mod_dav and pCloud,
// with its spaces as %20), as a whole URL, relative to the address asked,
// or with spaces and line breaks around it (2026-11-22). Every href is read
// here, once, as the decoded path it names, and told apart as the path
// asked about itself or one directly in it.

// A listing is read a response at a time (webdavListingResponses): what is
// kept of each is the path's name, kind, size and time, so a folder of a
// hundred thousand contents lists in a few megabytes, however the server
// writes its answer.

// webdavResponse is one path's answer in a listing.
type webdavResponse struct {
	Href     string `xml:"href"`
	Status   string `xml:"status"`
	Propstat []struct {
		Status string `xml:"status"`
		Prop   struct {
			ResourceType struct {
				Collection *struct{} `xml:"collection"`
			} `xml:"resourcetype"`
			ContentLength string `xml:"getcontentlength"`
			LastModified  string `xml:"getlastmodified"`
		} `xml:"prop"`
	} `xml:"propstat"`
}

const webdavPropfindBody = `<?xml version="1.0" encoding="utf-8"?>
<d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/></d:prop></d:propfind>`

// webdavListed is one path a listing names: whether it is the path asked
// about itself or one directly in it.
type webdavListed struct {
	entry       scheduledBackupStoreEntry
	self, child bool
	// refused is why the server didn't say of it, where it answered so for
	// the path asked about itself: with that it isn't known to be gone.
	refused error
}

// propfind lists a path (depth 0) or a folder and its entries (depth 1).
func (store *webdavBackupStore) propfind(relative, depth string, collection bool) ([]webdavListed, error) {
	asked, err := url.Parse(store.address(relative, collection))
	if err != nil {
		return nil, err
	}
	// A 500 or an empty 200 may be a path going meanwhile
	// (scheduled_backup_webdav_locked.go).
	var response *http.Response
	err = store.askAgain(webdavBackupRacedWaits, func(err error) bool {
		var raced webdavBackupRaced
		return errors.As(err, &raced)
	}, func() error {
		answer, err := store.request("PROPFIND", relative, collection, strings.NewReader(webdavPropfindBody), map[string]string{
			"Depth": depth, "Content-Type": "application/xml; charset=utf-8",
		})
		if err != nil {
			return err
		}
		if answer.StatusCode == http.StatusInternalServerError || answer.StatusCode == http.StatusOK {
			return webdavBackupRaced{webdavBackupStatusError("PROPFIND", answer)}
		}
		response = answer
		return nil
	})
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMultiStatus {
		return nil, webdavBackupStatusError("PROPFIND", response)
	}
	// Relative hrefs are read against the address that answered, a folder
	// asked again with its trailing slash included.
	if response.Request != nil && response.Request.URL != nil {
		asked = response.Request.URL
	}
	self := webdavCleanPath(asked.Path)
	listed := []webdavListed{}
	input := &webdavListingInput{reader: backupPlaceFile{ReadCloser: response.Body, remote: true}}
	err = webdavListingResponses(input, func(item *webdavResponse) {
		at, ok := webdavHrefPath(asked, item.Href)
		// A path answered as a whole with a status of its own other than
		// success (404 and the like) isn't there to list.
		if status := strings.TrimSpace(item.Status); !ok || (status != "" && !webdavStatusOK(status)) {
			if ok && at == self && webdavStatusRefused(status) {
				listed = append(listed, webdavListed{self: true, refused: fmt.Errorf("the WebDAV server answered %q for it", status)})
			}
			return
		}
		entry := scheduledBackupStoreEntry{Name: path.Base(at)}
		for _, propstat := range item.Propstat {
			if !webdavStatusOK(propstat.Status) {
				continue
			}
			if propstat.Prop.ResourceType.Collection != nil {
				entry.Dir = true
			}
			if size := strings.TrimSpace(propstat.Prop.ContentLength); size != "" {
				entry.Size, _ = strconv.ParseInt(size, 10, 64)
			}
			if modified := strings.TrimSpace(propstat.Prop.LastModified); modified != "" {
				entry.Modified, _ = http.ParseTime(modified)
			}
		}
		listed = append(listed, webdavListed{entry: entry, self: at == self, child: at != self && path.Dir(at) == self})
	})
	if input.over {
		return nil, fmt.Errorf("%w: %s", errBackupPlaceListTooLong, relative)
	}
	if err != nil {
		return nil, err
	}
	return listed, nil
}

// webdavListingResponses reads a listing's responses in turn, each one handed
// to each as it is read: those directly in its outer element, whatever that
// is named. One with no element at all fails as io.EOF.
func webdavListingResponses(input *webdavListingInput, each func(*webdavResponse)) error {
	decoder := xml.NewDecoder(input)
	depth := 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		switch token := token.(type) {
		case xml.StartElement:
			if depth == 1 && token.Name.Local == "response" {
				item := &webdavResponse{}
				if err := decoder.DecodeElement(item, &token); err != nil {
					return err
				}
				each(item)
				input.answered()
				continue
			}
			depth++
		case xml.EndElement:
			// The listing ends with its outer element; what may follow isn't read.
			if depth--; depth == 0 {
				return nil
			}
		}
	}
}

// errBackupPlaceListTooLong is a folder whose listing runs past what is read
// of one (webdavBackupListMost), or names one path at more length than any
// does (webdavBackupResponseMost): what it holds can't be told, nor anything
// in it found by listing, until fewer are there. Apart from a listing that
// fails for another reason, so the one that filled the folder can empty it.
var errBackupPlaceListTooLong = errors.New("the place lists more in a folder than is read of a listing")

// webdavListingInput is a listing as it is read: no more than
// webdavBackupListMost in all, nor webdavBackupResponseMost since the last
// response was read; over once a byte past either comes.
type webdavListingInput struct {
	reader io.Reader
	read   int64
	// since is what was read when the last response was.
	since int64
	over  bool
}

// answered marks a response read.
func (input *webdavListingInput) answered() {
	input.since = input.read
}

func (input *webdavListingInput) Read(buffer []byte) (int, error) {
	left := min(webdavBackupListMost-input.read, webdavBackupResponseMost-(input.read-input.since))
	if left <= 0 {
		// One more byte says whether the listing ended where it may.
		count, err := input.reader.Read(make([]byte, 1))
		if count > 0 {
			input.over = true
			return 0, errBackupPlaceListTooLong
		}
		return 0, err
	}
	if int64(len(buffer)) > left {
		buffer = buffer[:left]
	}
	count, err := input.reader.Read(buffer)
	input.read += int64(count)
	return count, err
}

// webdavHrefPath is the decoded path an href names, read against the
// address asked: a path from the server's root, a whole URL (its server
// left aside) or a path relative to the address, its escapes undone.
func webdavHrefPath(asked *url.URL, href string) (string, bool) {
	href = strings.TrimSpace(href)
	if href == "" {
		return "", false
	}
	parsed, err := url.Parse(href)
	if err != nil {
		// A character a URL can't hold, written as is.
		decoded, err := url.PathUnescape(href)
		if err != nil {
			return "", false
		}
		return webdavCleanPath(decoded), true
	}
	return webdavCleanPath(asked.ResolveReference(parsed).Path), true
}

// webdavCleanPath is a path from the root with no trailing slash, the way
// a folder and a file are compared.
func webdavCleanPath(value string) string {
	return path.Clean("/" + value)
}

// webdavStatusOK reads a status line ("HTTP/1.1 200 OK", or with no reason
// after the code) as success.
func webdavStatusOK(line string) bool {
	fields := strings.Fields(line)
	return len(fields) >= 2 && fields[1] == "200"
}

// webdavStatusRefused reads one as a path the server wouldn't or couldn't say
// of, rather than one that isn't there.
func webdavStatusRefused(line string) bool {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return false
	}
	switch code, _ := strconv.Atoi(fields[1]); code {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusLocked, http.StatusTooManyRequests:
		return true
	default:
		return code >= http.StatusInternalServerError
	}
}
