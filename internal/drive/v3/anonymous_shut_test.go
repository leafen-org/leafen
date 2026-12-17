package v3

import (
	"bytes"
	"context"
	"database/sql"
	"image"
	"image/png"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"leafen.org/leafen/internal/directory"
)

// linkDoors are the ways into a file with no sign-in: asked anew, and by the
// addresses given before, each good for a while.
type linkDoors struct {
	folder, file                string
	content, thumbnail, archive string
}

// doors opens a file's every way in, which all answer.
func (w *linkWorld) doors(folder, file string) linkDoors {
	w.t.Helper()
	made := linkDoors{folder: folder, file: file}
	made.content, _ = w.do("", "POST", Root+"files/"+file+"/contentLink", "")["url"].(string)
	link, _ := w.do("", "GET", Root+"files/"+file+"?fields=thumbnailLink", "")["thumbnailLink"].(string)
	made.thumbnail = link
	made.archive, _ = w.do("", "POST", Root+"files/archive", `{"fileIds":["`+folder+`"]}`)["downloadUrl"].(string)
	if made.content == "" || made.thumbnail == "" || made.archive == "" {
		w.t.Fatalf("a file open to anyone gives the addresses %+v", made)
	}
	made.answer(w, "before", http.StatusOK)
	return made
}

// answer asks each way in and tells one that answers another status.
func (made linkDoors) answer(w *linkWorld, when string, wanted int) {
	w.t.Helper()
	for what, address := range map[string]string{"the file": Root + "files/" + made.file, "its folder": Root + "files/" + made.folder,
		"its folder's list": inFolderQuery(made.folder), "its content": Root + "files/" + made.file + "?alt=media",
		"the content address given before": made.content, "the picture's address given before": made.thumbnail, "the archive's address given before": made.archive} {
		if got := w.status(address); got != wanted {
			w.t.Errorf("%s: %s answers %d, not %d", when, what, got, wanted)
		}
	}
	for what, asked := range map[string][2]string{"a content address": {Root + "files/" + made.file + "/contentLink", ""}, "an archive": {Root + "files/archive", `{"fileIds":["` + made.file + `"]}`}} {
		if got := w.ask("", "POST", asked[0], "application/json", asked[1]).Code; got != wanted {
			w.t.Errorf("%s: %s answers %d, not %d", when, what, got, wanted)
		}
	}
}

func linkPicture(t *testing.T) string {
	var out bytes.Buffer
	if err := png.Encode(&out, image.NewRGBA(image.Rect(0, 0, 40, 30))); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// Whatever closes a link, a setting of the organization's or a rule as much
// as the one who shared it, closes it with no sign-in at once, with the
// addresses given while it was open; and what closed it taken back opens it
// again, so that it was that and nothing else.
func TestALinkClosedClosesWithNoSignIn(t *testing.T) {
	w := newLinkWorld(t)
	ctx := context.Background()
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := w.api.store.DB().ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}
	set := func(values directory.Values) func() {
		return func() {
			t.Helper()
			if _, err := w.shared.Set(ctx, w.top, externalSharing, values); err != nil {
				t.Fatal(err)
			}
		}
	}
	patch := func(address, body string) func() {
		return func() { t.Helper(); w.do("ann", "PATCH", address, body) }
	}
	mine := w.folder("Open", "")
	ours := w.do("ann", "POST", Root+"drives?requestId=one", `{"name":"Synthetic drive"}`)["id"].(string)
	within := w.folder("Open in the drive", ours)
	inMine, inOurs := w.doorsTo(mine), w.doorsTo(within)
	exec(`INSERT INTO protection_rules (id, name, state, scope, condition, action, does, created_time, updated_time)
		VALUES ('p', 'p', 'ACTIVE', '{"everyone":true}', 'all_content.contains(''synthetic'')', '{"type":"blockAccess"}', 0, '', '')`)
	exec(`INSERT INTO protection_findings (file_id, rule_id, holds, time) SELECT id, 'p', 1, '' FROM files WHERE id IN (?, ?, ?, ?)`, mine, inMine.file, within, inOurs.file)
	rule := func(does driveRules) func() {
		return func() {
			t.Helper()
			exec(`UPDATE protection_rules SET does = ? WHERE id = 'p'`, int(does))
			w.api.protectionsChanged()
		}
	}
	trust := func(on bool, action string) func() {
		return func() {
			t.Helper()
			if err := w.api.writeTrust(ctx, func(tx *sql.Tx) error {
				if _, err := tx.ExecContext(ctx, `UPDATE trust_state SET on_since = ?`, map[bool]string{true: Now()}[on]); err != nil {
					return err
				}
				return putTrust(ctx, tx, &trustRule{ID: "t", Name: "t", State: ruleActive, Scope: protectionScope{Everyone: true}, Sharing: true,
					Conditions: []trustCondition{{Type: trustAccounts, Visitors: true}}, Action: action})
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	opened := directory.Values{"externalSharingMode": "ALLOWED", "allowPublishingFiles": true}
	both, drive := []linkDoors{inMine, inOurs}, []linkDoors{inOurs}
	for _, each := range []struct {
		what        string
		doors       []linkDoors
		close, open func()
	}{
		{"the link is taken off", both, func() { w.shut(mine); w.shut(within) }, func() { w.open(mine, "reader"); w.open(within, "reader") }},
		{"nothing is shared outside", both, set(directory.Values{"externalSharingMode": "DISALLOWED"}), set(opened)},
		{"only allowlisted domains are shared with", both, set(directory.Values{"externalSharingMode": "ALLOWLISTED_DOMAINS"}), set(opened)},
		{"nothing is published", both, set(directory.Values{"allowPublishingFiles": false}), set(opened)},
		{"a trust rule blocks it", both, trust(true, trustBlocks), trust(false, trustAllows)},
		{"a data protection rule keeps it inside", both, rule(ruleProtectedInside), rule(0)},
		{"a data protection rule says whom it is shared with", both, rule(ruleProtectedBySharing), rule(0)},
		{"the shared drive is its organization's", drive, patch(Root+"drives/"+ours, `{"restrictions":{"domainUsersOnly":true}}`), patch(Root+"drives/"+ours, `{"restrictions":{"domainUsersOnly":false}}`)},
		{"the shared drive is its members'", drive, patch(Root+"drives/"+ours, `{"restrictions":{"driveMembersOnly":true}}`), patch(Root+"drives/"+ours, `{"restrictions":{"driveMembersOnly":false}}`)},
		{"it is in the trash", both, func() {
			patch(Root+"files/"+mine, `{"trashed":true}`)()
			patch(Root+"files/"+within, `{"trashed":true}`)()
		}, func() {
			patch(Root+"files/"+mine, `{"trashed":false}`)()
			patch(Root+"files/"+within, `{"trashed":false}`)()
		}},
	} {
		each.close()
		for _, doors := range each.doors {
			doors.answer(w, each.what, http.StatusNotFound)
		}
		each.open()
		for _, doors := range each.doors {
			doors.answer(w, each.what+" no more", http.StatusOK)
		}
	}
	// While the rules are on and let it, it is open.
	trust(true, trustAllows)()
	inMine.answer(w, "a trust rule lets it", http.StatusOK)
}

// doorsTo opens a folder to anyone with the link and is every way into a
// picture in it.
func (w *linkWorld) doorsTo(folder string) linkDoors {
	w.t.Helper()
	file := w.file("picture.png", "image/png", linkPicture(w.t), folder)
	w.open(folder, "reader")
	return w.doors(folder, file)
}

// A file whose viewers may not download it is told of and not given: its
// content by no way, and in no archive. A folder whose access is limited,
// in one that is open, is as though it weren't there.
func TestWhatALinkDoesNotGiveWithNoSignIn(t *testing.T) {
	w := newLinkWorld(t)
	folder := w.folder("Open", "")
	doors := w.doorsTo(folder)
	w.do("ann", "PATCH", Root+"files/"+doors.file, `{"copyRequiresWriterPermission":true}`)
	if may := w.do("", "GET", Root+"files/"+doors.file+"?fields=capabilities", "")["capabilities"].(map[string]any); may["canDownload"] != false {
		t.Errorf("a file not to be downloaded says %v", may)
	}
	for what, got := range map[string]int{"its content": w.status(Root + "files/" + doors.file + "?alt=media"), "the content address given before": w.status(doors.content),
		"a content address": w.ask("", "POST", Root+"files/"+doors.file+"/contentLink", "", "").Code, "an archive": w.ask("", "POST", Root+"files/archive", "application/json", `{"fileIds":["`+folder+`"]}`).Code} {
		if got != http.StatusForbidden {
			t.Errorf("a file not to be downloaded: %s answers %d", what, got)
		}
	}
	if archive := w.ask("", "GET", doors.archive, "", ""); strings.Contains(archive.Body.String(), "picture.png") {
		t.Error("the archive asked for before holds a file not to be downloaded")
	}
	inner := w.folder("Inner", folder)
	inInner := w.doors(inner, w.file("picture.png", "image/png", linkPicture(t), inner))
	w.do("ann", "PATCH", Root+"files/"+inner, `{"inheritedPermissionsDisabled":true}`)
	inInner.answer(w, "its folder's access is limited", http.StatusNotFound)
	if list := w.ask("", "GET", inFolderQuery(folder), "", ""); list.Code != http.StatusOK || strings.Contains(list.Body.String(), "Inner") {
		t.Errorf("the folder above answers %d: %s", list.Code, list.Body)
	}
	// An earlier version is its writers' alone, by whatever it is asked.
	head := w.do("ann", "GET", Root+"files/"+doors.file+"?fields=headRevisionId", "")["headRevisionId"].(string)
	w.do("ann", "PATCH", Root+"files/"+doors.file, `{"copyRequiresWriterPermission":false}`)
	if got := w.ask("", "POST", Root+"files/"+doors.file+"/contentLink?revisionId="+url.QueryEscape(head), "", "").Code; got != http.StatusForbidden {
		t.Errorf("a version's content address answers %d", got)
	}
	// What a browser is sent to straight is saved, never run.
	page := w.file("page.html", "text/html", "<script>alert(1)</script>", folder)
	answer := w.ask("", "GET", Root+"files/"+page+"?alt=media", "", "")
	if header := answer.Header(); answer.Code != http.StatusOK || !strings.HasPrefix(header.Get("Content-Disposition"), "attachment") || !strings.HasPrefix(header.Get("Content-Security-Policy"), "sandbox") {
		t.Errorf("an HTML file answers %d with %v", answer.Code, header)
	}
}
