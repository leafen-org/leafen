package app

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// What a person needn't be asked for as they name a place for backups: a
// WebDAV folder that isn't there yet is made, and storage whose bucket can't
// be put before its address (MinIO at a number, or a name of one's own
// network) is asked with the bucket in the path. Either used to be refused
// as a place that can't be reached, with everything typed right.

// webdavFoldersMadeMost is how many folders of an address are made at most.
const webdavFoldersMadeMost = 8

// makeOwnFolder makes the folder the store's address names, and those it is
// in, after the server said there is none to put a folder in (409, RFC 4918
// 9.3.1).
func (store *webdavBackupStore) makeOwnFolder() error {
	return store.makeFolderAt(strings.TrimSuffix(store.root.Path, "/"), webdavFoldersMadeMost)
}

func (store *webdavBackupStore) makeFolderAt(path string, most int) error {
	address := *store.root
	address.Path, address.RawPath = path, ""
	folder := &webdavBackupStore{root: &address, username: store.username, password: store.password, client: store.client, ctx: store.ctx}
	for parentMade := false; ; parentMade = true {
		response, err := folder.request("MKCOL", "", true, nil, nil)
		if err != nil {
			return err
		}
		if response.StatusCode == http.StatusCreated || response.StatusCode == http.StatusOK || response.StatusCode == http.StatusMethodNotAllowed {
			return response.Body.Close()
		}
		answered := webdavBackupStatusError("MKCOL", response)
		parent := path[:max(strings.LastIndex(path, "/"), 0)]
		if response.StatusCode != http.StatusConflict || parentMade || parent == "" || most <= 1 {
			return answered
		}
		if err := store.makeFolderAt(parent, most-1); err != nil {
			return err
		}
	}
}

// makeBackupsFolder is MakeDir of the backups' folder, in a folder made first
// where it isn't there.
func (store *webdavBackupStore) makeBackupsFolder() error {
	err := store.MakeDir(scheduledBackupRootName)
	var answered webdavAnswer
	if errors.As(err, &answered) && answered.status == http.StatusConflict {
		if err := store.makeOwnFolder(); err != nil {
			return err
		}
		return store.MakeDir(scheduledBackupRootName)
	}
	return err
}

// s3NameLookup is how long the names of storage are looked up.
const s3NameLookup = 5 * time.Second

// s3AsksByPath says whether storage is asked with its bucket in the path: as
// chosen, or where the bucket can't come before the address — a number, or a
// name that leads somewhere while the bucket's own leads nowhere.
func s3AsksByPath(ctx context.Context, endpoint, bucket string, chosen bool) bool {
	address, err := url.Parse(strings.TrimSpace(endpoint))
	if chosen || err != nil || address.Hostname() == "" || bucket == "" {
		return chosen
	}
	host := address.Hostname()
	if net.ParseIP(host) != nil {
		return true
	}
	ctx, cancel := context.WithTimeout(ctx, s3NameLookup)
	defer cancel()
	_, err = net.DefaultResolver.LookupHost(ctx, bucket+"."+host)
	var unknown *net.DNSError
	if !errors.As(err, &unknown) || !unknown.IsNotFound {
		return false
	}
	_, err = net.DefaultResolver.LookupHost(ctx, host)
	return err == nil
}
