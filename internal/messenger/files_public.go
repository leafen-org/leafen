package messenger

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A file anyone with its link may read, as Slack's external links
// (files.sharedPublicURL, files.revokePublicURL): the file's "…" menu makes
// one — any member for a file in a public channel, its uploader alone
// otherwise — and its uploader takes it away. The link,
// <server>/messenger/files-pub/<file>-<secret>, opens a page of the file
// for anyone, logged in or not (files_public_page.go); its secret is made
// from when it was shared, so a link taken away stays dead and sharing again
// makes a new one. A workspace's administrators turn the sharing off in its
// rules (public_file_sharing), which takes every link of the organization's
// files away.

// publicSecretLength is how many hex digits a link's secret has.
const publicSecretLength = 20

func (w *web) registerPublicFiles(api *slackapi.API) {
	api.Handle("files.sharedPublicURL", changing(w.filesSharePublic))
	api.Handle("files.revokePublicURL", changing(w.filesRevokePublic))
}

// publicSecret is a file's link's secret, for the time it was shared.
func (w *web) publicSecret(ctx context.Context, file string, at int64) (string, error) {
	signed, err := w.sign(ctx, "public:"+file, at)
	if err != nil {
		return "", err
	}
	return signed[:publicSecretLength], nil
}

// publicHash is what the file keeps of its link's secret.
func publicHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// publicLink is the address of a file's link for anyone, "" for a file with
// none.
func (w *web) publicLink(ctx context.Context, file store.File) string {
	if file.PublicAt == 0 {
		return ""
	}
	secret, err := w.publicSecret(ctx, file.ID, file.PublicAt)
	if err != nil {
		return ""
	}
	return w.origin() + Prefix + "files-pub/" + file.ID + "-" + secret
}

// publicObject puts a file's link for anyone on its object, as Slack's
// public_url_shared and permalink_public.
func (w *web) publicObject(ctx context.Context, file store.File, object map[string]any) {
	if file.Given() || file.URL != "" {
		return
	}
	link := w.publicLink(ctx, file)
	object["public_url_shared"] = link != ""
	if link != "" {
		object["permalink_public"] = link
	}
}

// publicOK refuses a file that has no link for anyone of its kind: a canvas,
// a list, or one kept elsewhere.
func publicOK(file store.File) error {
	if file.Given() || file.URL != "" || file.StoredKey == "" {
		return slackapi.Refuse("public_file_type_not_allowed")
	}
	return nil
}

// inPublicChannel says whether a file is shared in a public channel.
func (w *web) inPublicChannel(ctx context.Context, me caller, file store.File) (bool, error) {
	shares, err := me.data.FileShares(ctx, file.PK)
	if err != nil {
		return false, err
	}
	for _, share := range shares {
		channel, err := me.data.ChannelByPK(ctx, me.user.PK, share.Conversation)
		if errors.Is(err, store.ErrNotFound) {
			continue
		} else if err != nil {
			return false, err
		}
		if channel.Kind == "public" {
			return true, nil
		}
	}
	return false, nil
}

func (w *web) filesSharePublic(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	if err := publicOK(file); err != nil {
		return nil, err
	}
	set, err := rulesOf(ctx, me.data, me.workspace.ID)
	if err != nil {
		return nil, err
	}
	if !set.PublicFiles {
		return nil, slackapi.Refuse("not_allowed")
	}
	// Its uploader, or anyone for a file in a public channel.
	if file.User != me.user.PK {
		public, err := w.inPublicChannel(ctx, me, file)
		if err != nil {
			return nil, err
		}
		if !public {
			return nil, slackapi.Refuse("no_permission")
		}
	}
	if file.PublicAt == 0 {
		now := w.now()
		secret, err := w.publicSecret(ctx, file.ID, now.UnixMicro())
		if err != nil {
			return nil, err
		}
		if err := me.data.Write(ctx, func(writer *store.Writer) error {
			if err := writer.SharePublic(file.PK, publicHash(secret), now); err != nil {
				return err
			}
			return w.audit(writer, me, "file_public_link_created", map[string]any{"type": "file", "file": map[string]any{"id": file.ID, "name": file.Name, "filetype": file.Filetype}}, nil)
		}); err != nil {
			return nil, err
		}
		file.PublicAt = now.UnixMicro()
		w.tellFileReach(ctx, me, file, realtime.Event{"type": "file_public", "file_id": file.ID, "file": map[string]any{"id": file.ID}, "event_ts": store.TS(now.UnixMicro())})
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	// Whole, with its comments as Slack's answer has them: none here.
	object, err := w.wholeFile(ctx, me, file, people)
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"file": object, "comments": []any{}, "paging": map[string]any{"count": 100, "total": 0, "page": 1, "pages": 0}}, nil
}

func (w *web) filesRevokePublic(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.people.member(ctx, call)
	if err != nil {
		return nil, err
	}
	file, err := w.file(ctx, me, call)
	if err != nil {
		return nil, err
	}
	// Its uploader alone takes the link away.
	if file.User != me.user.PK {
		return nil, slackapi.Refuse("no_permission")
	}
	var was bool
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if was, err = writer.RevokePublic(file.PK); err != nil || !was {
			return err
		}
		return w.audit(writer, me, "file_public_link_revoked", map[string]any{"type": "file", "file": map[string]any{"id": file.ID, "name": file.Name, "filetype": file.Filetype}}, nil)
	}); err != nil {
		return nil, err
	}
	file.PublicAt = 0
	if was {
		w.tellFileReach(ctx, me, file, realtime.Event{"type": "file_change", "file_id": file.ID, "file": map[string]any{"id": file.ID}, "event_ts": store.TS(w.now().UnixMicro())})
	}
	return w.publicAnswer(ctx, me, file)
}

// publicAnswer is the file as it is now.
func (w *web) publicAnswer(ctx context.Context, me caller, file store.File) (slackapi.Result, error) {
	people, err := me.data.PeopleByPK(ctx, me.workspace, []int64{file.User})
	if err != nil {
		return nil, err
	}
	return slackapi.Result{"file": w.fileObject(ctx, file, people)}, nil
}

// tellFileReach tells everyone who may see a file: its uploader, those it was
// given to, and the people of the conversations it is shared in; and the
// apps of where it reaches.
func (w *web) tellFileReach(ctx context.Context, me caller, file store.File, event realtime.Event) {
	accounts := map[string]bool{}
	if reached, err := me.data.FileAccounts(ctx, file.PK); err == nil {
		for _, account := range reached {
			accounts[account] = true
		}
	}
	shares, err := me.data.FileShares(ctx, file.PK)
	w.placeFileEvent(ctx, me.data, file, me.workspace.ID, shares, event)
	if err == nil {
		seen := map[int64]bool{}
		for _, share := range shares {
			if seen[share.Conversation] {
				continue
			}
			seen[share.Conversation] = true
			if members, err := me.data.MemberAccounts(ctx, share.Conversation); err == nil {
				for _, account := range members {
					accounts[account] = true
				}
			}
		}
	}
	w.live.Send(slices.Collect(maps.Keys(accounts)), event)
}

// publicFileOf is the file a link for anyone opens: its key is
// <file>-<secret>.
func (w *web) publicFileOf(ctx context.Context, data *store.Store, key string) (store.File, bool) {
	cut := strings.LastIndexByte(key, '-')
	if cut <= 0 || len(key)-cut-1 != publicSecretLength {
		return store.File{}, false
	}
	id, secret := key[:cut], key[cut+1:]
	file, err := data.FileByPublicHash(ctx, publicHash(secret))
	if err != nil || file.ID != id || file.Hidden || publicOK(file) != nil {
		return store.File{}, false
	}
	return file, true
}

// revokeOrgPublic takes every link for anyone of an organization's files
// away, as a workspace's administrators turn the sharing off.
func revokeOrgPublic(writer *store.Writer, org string) error {
	_, err := writer.RevokeOrgPublic(org)
	return err
}
