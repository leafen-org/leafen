package messenger

import (
	"context"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// How an import is brought in: its people, its conversations, then each
// one's messages a few hundred at a time, so whoever writes meanwhile waits
// for none of it; its files last. Stopped, or the server started anew, it
// goes on from the conversation it was at: a message that came stays.

// oldAtOnce is how many messages come in one write.
const oldAtOnce = 300

func (imports *importer) bring(ctx context.Context, data *store.Store, one *store.Import, plan *importPlan) error {
	w := imports.web
	export, done, err := w.openExport(ctx, one.StoredKey)
	if err != nil {
		return err
	}
	defer done()
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return err
	}
	// It comes into the workspace it was opened in (one opened before
	// imports were a workspace's, into the organization's first).
	at := slices.IndexFunc(workspaces, func(workspace store.Workspace) bool {
		return workspace.Org == one.Org && workspace.ID == plan.Workspace
	})
	if at < 0 {
		at = slices.IndexFunc(workspaces, func(workspace store.Workspace) bool { return workspace.Org == one.Org })
	}
	if at < 0 {
		return store.ErrNotFound
	}
	workspace := workspaces[at]
	carry := &carrier{org: one.Org, users: map[string]store.User{}, channels: map[string]store.Made{}, origin: w.origin(), place: workspace}
	if err := imports.people(ctx, data, *one, plan, export, carry); err != nil {
		return err
	}
	conversations := map[string]slackexport.Conversation{}
	for _, conversation := range export.Conversations {
		conversations[conversation.ID] = conversation
	}
	// Every conversation is there before any message comes: one may name
	// another.
	for at := range plan.Channels {
		if err := imports.conversation(ctx, data, *one, workspace, &plan.Channels[at], conversations[plan.Channels[at].ID], carry); err != nil {
			return err
		}
	}
	imports.tellAll(data, *one)
	for at := range plan.Channels {
		channel := &plan.Channels[at]
		made, ok := carry.channels[channel.ID]
		if channel.Done || !ok {
			continue
		}
		if err := imports.messages(ctx, data, one, plan, channel, conversations[channel.ID], made, export, carry); err != nil {
			return err
		}
		channel.Done = true
		if err := w.keepImport(ctx, data, one, *plan); err != nil {
			return err
		}
	}
	if !plan.Files {
		return nil
	}
	return imports.files(ctx, data, one, plan)
}

// people makes whoever of the export has no one here a name, and the bots
// that wrote.
func (imports *importer) people(ctx context.Context, data *store.Store, one store.Import, plan *importPlan, export *slackexport.Export, carry *carrier) error {
	w := imports.web
	users := map[string]slackexport.User{}
	for _, user := range export.Users {
		users[user.ID] = user
	}
	for chunk := range slices.Chunk(plan.People, oldAtOnce) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			for _, person := range chunk {
				if person.ID == slackbotID {
					continue
				}
				as := person.As
				if as == "" {
					var err error
					if as, err = writer.Brought(one.SourceTeam, person.ID); err != nil {
						return err
					}
				}
				user, from := store.User{ID: as}, users[person.ID]
				var err error
				if as != "" {
					if user.PK, err = writer.UserNumber(as); errors.Is(err, store.ErrNotFound) {
						as = ""
					} else if err != nil {
						return err
					}
				}
				if as == "" {
					if user, err = writer.ImportedUser(one.Org, person.ID, person.Name, person.Email, from.Profile.Title, person.Bot, w.now()); err != nil {
						return err
					}
				}
				carry.users[person.ID] = user
				if from.Profile.BotID != "" {
					carry.users["bot:"+from.Profile.BotID] = user
				}
				if err := writer.Bring(one.SourceTeam, person.ID, "user", user.ID, one.ID); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// conversation makes a conversation of the export, or finds the one it goes
// into, with those of it who are here.
func (imports *importer) conversation(ctx context.Context, data *store.Store, one store.Import, workspace store.Workspace,
	channel *importChannel, from slackexport.Conversation, carry *carrier) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if channel.Into == "skip" {
		return nil
	}
	members, here := []int64{}, 0
	for _, id := range from.Members {
		user, ok := carry.users[id]
		if !ok {
			continue
		}
		person, err := data.PeopleByPK(ctx, workspace, []int64{user.PK})
		if err != nil {
			return err
		}
		if person[user.PK].Role != "" {
			here++
		} else if from.Kind == "public" {
			// A channel anyone reads counts those here alone.
			continue
		}
		members = append(members, user.PK)
	}
	if from.Kind != "public" && here == 0 {
		// Nobody here may read it, whoever brings the rest.
		channel.Into = "skip"
		return nil
	}
	into := channel.Into
	if into == "new" {
		into = ""
	}
	made := store.Made{}
	err := data.Write(ctx, func(writer *store.Writer) error {
		var err error
		if into == "" && (from.Kind == "im" || from.Kind == "mpim") {
			if into, err = writer.Brought(one.SourceTeam, from.ID); err != nil {
				return err
			}
		} else if into == "" {
			// A channel that came before goes where it went, unless that was
			// another workspace: then this one has its own.
			if into, err = writer.BroughtInto(one.SourceTeam, from.ID, workspace.ID); err != nil {
				return err
			}
		}
		if into == "" && (from.Kind == "im" || from.Kind == "mpim") {
			if into, err = writer.Between(one.Org, from.Kind, members); err != nil {
				return err
			}
		}
		if into != "" {
			made.ID = into
			if made.PK, err = writer.ConversationNumber(into); err == nil {
				return writer.Bring(one.SourceTeam, from.ID, "conversation", made.ID, one.ID)
			} else if !errors.Is(err, store.ErrNotFound) {
				return err
			}
		}
		created := time.Unix(from.Created, 0)
		conversation := store.Conversation{Kind: from.Kind, Org: one.Org, CreatedBy: carry.users[from.Creator].PK, At: created, Members: members}
		if from.Kind == "public" || from.Kind == "private" {
			conversation.Workspaces = []string{workspace.ID}
			if conversation.Name, err = writer.ChannelName(one.Org, from.Name); err != nil {
				return err
			}
		}
		if made, err = writer.ImportedConversation(from.ID, conversation); err != nil {
			return err
		}
		for _, said := range []struct {
			what slackexport.Said
			set  func(int64, string, int64, time.Time) error
		}{{from.Topic, writer.SetTopic}, {from.Purpose, writer.SetPurpose}} {
			if said.what.Value != "" {
				if err := said.set(made.PK, carry.text(said.what.Value), carry.users[said.what.Creator].PK, created); err != nil {
					return err
				}
			}
		}
		if from.Archived {
			if err := writer.SetArchived(made.PK, true, created); err != nil {
				return err
			}
		}
		return writer.Bring(one.SourceTeam, from.ID, "conversation", made.ID, one.ID)
	})
	if err != nil {
		return err
	}
	carry.channels[from.ID], channel.Into = made, made.ID
	return nil
}

// messages brings a conversation's messages, day by day.
func (imports *importer) messages(ctx context.Context, data *store.Store, one *store.Import, plan *importPlan, channel *importChannel,
	from slackexport.Conversation, made store.Made, export *slackexport.Export, carry *carrier) error {
	threads, newest, told := map[int64]bool{}, int64(0), time.Now()
	// What a bridge has brought or sent already comes as itself: a channel
	// joined to Slack for a while is merged with its export, not doubled.
	bridged, err := data.BridgedHere(ctx, made.PK)
	if err != nil {
		return err
	}
	for _, day := range export.Days(from) {
		messages, err := export.Messages(day)
		if err != nil {
			return err
		}
		messages = slices.DeleteFunc(messages, func(message slackexport.Message) bool { _, here := bridged[message.TS]; return here })
		for at := range messages {
			if local, here := bridged[messages[at].ThreadTS]; here {
				messages[at].ThreadTS = store.TS(local)
			}
		}
		if err := imports.writers(ctx, data, *one, messages, carry); err != nil {
			return err
		}
		for chunk := range slices.Chunk(messages, oldAtOnce) {
			if err := ctx.Err(); err != nil {
				return err
			}
			added := 0
			if err := data.Write(ctx, func(writer *store.Writer) error {
				added = 0
				for _, message := range chunk {
					old, ok := carry.message(made.PK, message)
					if !ok {
						continue
					}
					fresh, err := writer.Old(old)
					if err != nil {
						return err
					}
					// What an earlier run brought counts as what this one
					// brings: threads and where people read are settled from
					// the whole conversation, so a run gone on with ends as one
					// that never stopped.
					newest = max(newest, old.TS)
					if old.ThreadTS != 0 {
						threads[old.ThreadTS] = true
					}
					if !fresh {
						continue
					}
					added++
					for _, file := range message.Files {
						if _, _, err := shareOld(writer, one.Org, file, made.PK, old, carry); err != nil {
							return err
						}
					}
				}
				return nil
			}); err != nil {
				return err
			}
			channel.Messages += added
			plan.Messages += added
			if imports.kept != nil {
				imports.kept(added)
			}
			if time.Since(told) > 2*time.Second {
				told = time.Now()
				if err := imports.web.keepImport(ctx, data, one, *plan); err != nil {
					return err
				}
			}
		}
	}
	return data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SettleOldThreads(made.PK, slices.Sorted(maps.Keys(threads))); err != nil {
			return err
		}
		for _, pin := range from.Pins {
			ts, ok := slackexport.Time(pin.TS)
			if !ok || !writer.HasMessage(made.PK, ts) {
				continue
			}
			if err := writer.Pin(made.PK, ts, carry.users[pin.User].PK, time.UnixMicro(ts)); err != nil && !errors.Is(err, store.ErrExists) {
				return err
			}
		}
		return writer.SettleOld(made.PK, newest)
	})
}

// writers makes a name for each bot and app that wrote and is no user of
// the export.
func (imports *importer) writers(ctx context.Context, data *store.Store, one store.Import, messages []slackexport.Message, carry *carrier) error {
	for _, message := range messages {
		if _, ok := carry.writer(message); ok || message.User == slackbotID {
			continue
		}
		key, wanted, bot := message.User, message.User, false
		name := message.UserProfile.RealName
		if key == "" {
			bot = true
			for _, given := range []string{message.BotID, message.Username} {
				if key == "" && given != "" {
					key = "bot:" + given
				}
			}
			name = message.BotProfile.Name
			if name == "" {
				name = message.Username
			}
		}
		if key == "" {
			continue
		}
		if name == "" {
			name = strings.TrimPrefix(key, "bot:")
		}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			as, err := writer.Brought(one.SourceTeam, key)
			if err != nil {
				return err
			}
			if as != "" {
				if pk, err := writer.UserNumber(as); err == nil {
					carry.users[key] = store.User{PK: pk, ID: as}
					return nil
				}
			}
			user, err := writer.ImportedUser(one.Org, wanted, name, "", "", bot, imports.web.now())
			if err != nil {
				return err
			}
			carry.users[key] = user
			return writer.Bring(one.SourceTeam, key, "user", user.ID, one.ID)
		}); err != nil {
			return err
		}
	}
	return nil
}

// shareOld puts a message's file where it was, its bytes to be fetched; it
// says whether the file came now.
func shareOld(writer *store.Writer, org string, file slackexport.File, conversation int64, on store.Old, carry *carrier) (int64, bool, error) {
	if file.ID == "" || file.Mode == "tombstone" || file.Mode == "hidden_by_limit" {
		return 0, false, nil
	}
	address := file.Download
	if address == "" {
		address = file.Private
	}
	if parsed, err := url.Parse(address); err != nil || parsed.Scheme != "https" {
		address = ""
	}
	user := carry.users[file.User].PK
	if user == 0 {
		user = on.User
	}
	return writer.ShareOld(store.OldFile{ID: file.ID, Org: org, Name: file.Name, Title: file.Title, Mimetype: file.Mimetype, Filetype: file.Filetype, User: user, Size: file.Size,
		CreatedAt: file.Created, URL: address}, conversation, on.TS)
}

// oldFileWait is how long a file may take to come.
const oldFileWait = 10 * time.Minute

// files fetches the files from where Slack keeps them, by the addresses the
// export gives; one that won't come stays a name.
func (imports *importer) files(ctx context.Context, data *store.Store, one *store.Import, plan *importPlan) error {
	plan.Brought, plan.Left = 0, 0
	for after := int64(0); ; {
		files, pks, err := data.Elsewhere(ctx, one.Org, after, 50)
		if err != nil || len(files) == 0 {
			return err
		}
		for at, file := range files {
			if err := ctx.Err(); err != nil {
				return err
			}
			after = pks[at]
			if err := imports.fetch(ctx, data, file, pks[at]); err != nil {
				plan.Left++
			} else {
				plan.Brought++
			}
		}
		if err := imports.web.keepImport(ctx, data, one, *plan); err != nil {
			return err
		}
	}
}

var errNotFetched = errors.New("messenger: the file didn't come")

// slackHost says whether an address is Slack's own: what is asked there
// carries the export's word for its files, for nobody else.
func slackHost(address *url.URL) bool {
	host := strings.ToLower(address.Hostname())
	return address.Scheme == "https" && (host == "slack.com" || strings.HasSuffix(host, ".slack.com") || strings.HasSuffix(host, ".slack-edge.com") || strings.HasSuffix(host, ".slack-files.com"))
}

func (imports *importer) fetch(ctx context.Context, data *store.Store, file store.OldFile, pk int64) error {
	w := imports.web
	w.service.mu.RLock()
	area := w.service.files
	w.service.mu.RUnlock()
	address, err := url.Parse(file.URL)
	if err != nil || !slackHost(address) || area == nil {
		return errNotFetched
	}
	ctx, cancel := context.WithTimeout(ctx, oldFileWait)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address.String(), nil)
	if err != nil {
		return err
	}
	client := *w.appClient
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) > 5 || !slackHost(next.URL) {
			return errNotFetched
		}
		return nil
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	// A page in place of the file is Slack asking for a sign-in.
	if response.StatusCode != http.StatusOK || strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") && !strings.HasSuffix(strings.ToLower(file.Name), ".html") {
		return errNotFetched
	}
	kept, err := os.CreateTemp("", "leafen-import-*")
	if err != nil {
		return err
	}
	defer os.Remove(kept.Name())
	defer kept.Close()
	size, err := io.Copy(kept, io.LimitReader(response.Body, maxFileSize+1))
	if err != nil {
		return err
	}
	if size > maxFileSize {
		return errNotFetched
	}
	if _, err := kept.Seek(0, io.SeekStart); err != nil {
		return err
	}
	stored, err := area.Put(ctx, kept, size)
	if err != nil {
		return err
	}
	return data.Write(ctx, func(writer *store.Writer) error { return writer.StoreOld(pk, stored.Key, size) })
}
