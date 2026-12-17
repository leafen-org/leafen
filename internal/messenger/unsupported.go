package messenger

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/guard"
	"leafen.org/leafen/internal/messenger/ids"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// Who uses software the messenger's screens no longer run on, as Slack's
// admin.users.unsupportedVersions.export: the browsers the workspace's
// people are logged in with, older than the oldest each is built for, sent
// to the one asking as a zipped CSV in their own direct messages. The
// screens are a browser's, in Leafen's app too, so a browser's version is
// what their support goes by.

// version is a browser's, or a system's: 16.4 is {16, 4}.
type version [2]int

func (v version) before(other version) bool {
	return v[0] < other[0] || v[0] == other[0] && v[1] < other[1]
}

func (v version) String() string { return strconv.Itoa(v[0]) + "." + strconv.Itoa(v[1]) }

// software is what a user agent says draws the page: how it is found there,
// in the order looked for — every browser on an iPhone or iPad is the
// system's own, and each made of Chrome says Chrome's version — and the
// oldest version the screens are built for (the web build's own targets,
// messenger-web's vite.config.ts leaving them as they come).
var software = []struct {
	name  string
	found *regexp.Regexp
	since version
}{
	{"iOS", regexp.MustCompile(`(?:iPhone|iPad|iPod)[^)]*? OS (\d+)[_.](\d+)`), version{16, 4}},
	{"Edge", regexp.MustCompile(`Edg(?:A|e)?/(\d+)\.(\d+)`), version{111, 0}},
	{"Chrome", regexp.MustCompile(`(?:Chrome|Chromium)/(\d+)\.(\d+)`), version{111, 0}},
	{"Firefox", regexp.MustCompile(`Firefox/(\d+)\.(\d+)`), version{114, 0}},
	{"Safari", regexp.MustCompile(`Version/(\d+)\.(\d+)[^ ]* (?:Mobile/\S+ )?Safari/`), version{16, 4}},
}

// unsupported is the software a user agent names and its version, and the
// oldest version supported, where its own is older than that.
func unsupported(userAgent string) (name string, has, since version, old bool) {
	for _, one := range software {
		found := one.found.FindStringSubmatch(userAgent)
		if found == nil {
			continue
		}
		has[0], _ = strconv.Atoi(found[1])
		has[1], _ = strconv.Atoi(found[2])
		return one.name, has, one.since, has.before(one.since)
	}
	return "", has, since, false
}

// unsupportedSince is how far back sessions are looked at where the call
// doesn't say, as Slack's: six months.
const unsupportedSince = 6

// unsupportedExport answers once the list is on its way. Slack's
// date_end_of_support picks among support that ended on different days;
// here it ends with the build the server runs, the one there is.
func (w *web) unsupportedExport(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminIn(ctx, call)
	if err != nil {
		return nil, err
	}
	if w.checks.Sessions == nil {
		return nil, slackapi.Refuse("not_supported")
	}
	started, err := number(call, "date_sessions_started", 0)
	if err != nil || started < 0 {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	if _, err := number(call, "date_end_of_support", 0); err != nil {
		return nil, slackapi.Refuse("invalid_arguments")
	}
	since := time.Unix(int64(started), 0)
	if started == 0 {
		since = w.now().AddDate(0, -unsupportedSince, 0)
	}
	people, accounts, err := workspaceAccounts(ctx, me)
	if err != nil {
		return nil, err
	}
	// Whom the server lets read no one's sign-ins is told so now.
	if len(accounts) > 0 {
		if _, err := w.checks.Sessions(ctx, me.account, accounts[0]); err != nil {
			return nil, signInsRefusal(err)
		}
	}
	guard.Go("unsupported versions export", func() {
		guard.Failed("unsupported versions export", w.sendUnsupported(context.WithoutCancel(ctx), me, people, accounts, since))
	})
	return slackapi.Result{}, nil
}

// sendUnsupported reads the people's sessions, and sends the list.
func (w *web) sendUnsupported(ctx context.Context, me caller, people map[string]store.Member, accounts []string, since time.Time) error {
	var table bytes.Buffer
	table.WriteString("\ufeff")
	rows := csv.NewWriter(&table)
	_ = rows.Write([]string{"user_id", "name", "email", "software", "version", "supported_from", "device", "session_started", "last_used"})
	found := map[string]bool{}
	for _, id := range accounts {
		person := people[id]
		if person.Deactivated {
			continue
		}
		sessions, err := w.checks.Sessions(ctx, me.account, id)
		if err != nil {
			return err
		}
		for _, one := range sessions {
			name, has, oldest, old := unsupported(one.UserAgent)
			if !old || one.LastUsed.Before(since) {
				continue
			}
			found[person.ID] = true
			_ = rows.Write([]string{person.ID, safeCell(person.Name()), safeCell(person.Profile.Email), name, has.String(), oldest.String(), safeCell(one.Device),
				one.Created.UTC().Format(time.RFC3339), one.LastUsed.UTC().Format(time.RFC3339)})
		}
	}
	rows.Flush()
	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	inside, err := archive.Create("unsupported_versions.csv")
	if err != nil {
		return err
	}
	if _, err := inside.Write(table.Bytes()); err != nil {
		return err
	}
	if err := archive.Close(); err != nil {
		return err
	}
	text := map[bool]string{true: "지원이 끝난 소프트웨어를 쓰는 멤버가 없습니다.", false: "No members use unsupported software."}
	korean := false
	if w.service.language != nil {
		said, err := w.service.language(ctx, me.account.UserID)
		korean = err == nil && strings.HasPrefix(said, "ko")
	}
	if count := strconv.Itoa(len(found)); len(found) > 0 {
		text = map[bool]string{true: "지원이 끝난 소프트웨어를 쓰는 멤버 " + count + "명의 목록입니다.", false: "Members who use unsupported software: " + count + "."}
	}
	return w.handOver(ctx, me, "unsupported_versions.zip", packed.Bytes(), text[korean])
}

// handOver sends someone a file made for them, with a line, in their own
// direct messages, said by the messenger itself.
func (w *web) handOver(ctx context.Context, me caller, name string, content []byte, text string) error {
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	if area == nil {
		return errors.New("messenger: no place for files")
	}
	channel, err := w.directBetween(ctx, me, me.user.PK)
	if err != nil {
		return err
	}
	id, err := ids.New(ids.File)
	if err != nil {
		return err
	}
	stored, err := area.Put(ctx, bytes.NewReader(content), int64(len(content)))
	if err != nil {
		return err
	}
	mimetype, filetype := fileKind(name)
	blocks, _ := json.Marshal([]map[string]any{{"type": "rich_text", "elements": []map[string]any{
		{"type": "rich_text_section", "elements": []map[string]any{{"type": "text", "text": text}}}}}})
	var ts int64
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		now := w.now()
		if err := writer.StartUpload(id, me.user.PK, name, int64(len(content)), now); err != nil {
			return err
		}
		if _, err := writer.Uploaded(id, stored.Key); err != nil {
			return err
		}
		file, err := writer.CompleteUpload(id, me.user.PK, me.workspace.Org, "", mimetype, filetype, now)
		if err != nil {
			return err
		}
		if ts, err = writer.Post(store.Message{Conversation: channel.PK, Text: text, Blocks: string(blocks), Metadata: `{"slackbot":"1"}`,
			Marks: store.MarkFile, At: now}); err != nil {
			return err
		}
		return writer.ShareFile(file.PK, channel.PK, ts, me.user.PK, now)
	}); err != nil {
		_ = area.Delete(context.WithoutCancel(ctx), stored.Key)
		return err
	}
	posted, err := me.data.Message(ctx, channel.PK, ts)
	if err != nil {
		return err
	}
	w.sendMessage(ctx, me, channel, w.messageWithFiles(ctx, posted, nil, me.workspace.ID))
	return nil
}
