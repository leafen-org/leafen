package messenger

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"leafen.org/leafen/internal/messenger/slackexport"
	"leafen.org/leafen/internal/messenger/store"
)

// How an import is brought in: its people, its conversations, then each
// one's messages a few hundred at a time, so whoever writes meanwhile waits
// for none of it; its files last. Stopped, or the server started anew, it
// goes on from the conversation it was at: a message that came stays.

// oldAtOnce is how many messages come in one write at most (inTurns).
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
	carry := &carrier{org: one.Org, users: map[string]store.User{}, channels: map[string]store.Made{}, origin: w.origin(), place: workspace, canvases: map[string]string{},
		canvasIDs: map[string]string{}, apps: export.Apps(), groups: map[string]bool{}}
	groups, err := data.Usergroups(ctx, one.Org, true)
	if err != nil {
		return err
	}
	for _, group := range groups {
		carry.groups[group.ID] = true
	}
	canvases, err := export.Canvases()
	if err != nil {
		return err
	}
	for _, canvas := range canvases {
		carry.canvases[canvas.ID] = canvas.Title
	}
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
	// Canvases come with the files, before the lines that name them.
	if plan.Files {
		if err := imports.canvases(ctx, data, *one, export, carry); err != nil {
			return err
		}
	}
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
	if err := imports.canvasTabs(ctx, data, *one, carry); err != nil {
		return err
	}
	return imports.files(ctx, data, one, plan)
}

// people makes whoever of the export has no one here a name, and the bots
// that wrote. One who came as a name before and is someone here now has what
// they wrote then too: the ID they had on Slack says it was them.
func (imports *importer) people(ctx context.Context, data *store.Store, one store.Import, plan *importPlan, export *slackexport.Export, carry *carrier) error {
	w := imports.web
	users := map[string]slackexport.User{}
	for _, user := range export.Users {
		users[user.ID] = user
	}
	brought, err := data.BroughtPeople(ctx, one.SourceTeam)
	if err != nil {
		return err
	}
	for _, person := range plan.People {
		before, known := brought[person.ID]
		if person.As == "" || !known || before.Account || before.ID == person.As || person.Bot {
			continue
		}
		pks := map[string]int64{}
		if err := data.Write(ctx, func(writer *store.Writer) error {
			for _, id := range []string{before.ID, person.As} {
				pk, err := writer.UserNumber(id)
				if err != nil && !errors.Is(err, store.ErrNotFound) {
					return err
				}
				pks[id] = pk
			}
			return nil
		}); err != nil {
			return err
		}
		if pks[before.ID] == 0 || pks[person.As] == 0 {
			continue
		}
		if err := w.claimInTurns(ctx, data, store.User{PK: pks[before.ID], ID: before.ID}, store.User{PK: pks[person.As], ID: person.As}); err != nil {
			return err
		}
	}
	return inTurns(ctx, data, len(plan.People), func(writer *store.Writer, at int) error {
		person := plan.People[at]
		if person.ID == slackbotID {
			return nil
		}
		as := person.As
		if before := brought[person.ID]; as == "" && !(person.Apart && before.Account) {
			as = before.ID
		}
		own := false
		if as == "" && carry.place.ID == one.SourceTeam {
			// This workspace's own export names everyone as they are.
			as, own = person.ID, true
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
			own = false
			if user, err = writer.ImportedUser(one.Org, person.ID, person.Name, person.Email, from.Profile.Title, person.Bot, w.now()); err != nil {
				return err
			}
		}
		carry.users[person.ID] = user
		if from.Profile.BotID != "" {
			carry.users["bot:"+from.Profile.BotID] = user
		}
		if own {
			return nil
		}
		if err := writer.Bring(one.SourceTeam, person.ID, "user", user.ID, one.ID); err != nil || !person.Said {
			return err
		}
		return writer.Decide(one.SourceTeam, person.ID)
	}, nil)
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
		// What it made goes with it, should it be taken back.
		if err := writer.MadeBy(made.PK, one.ID); err != nil {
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
	// What came is counted in the writes that bring it, so a run gone on with
	// after the server ended counts what came after it last said how far it
	// was, as one that never stopped.
	counted, err := data.Counted(ctx, one.ID, channel.ID, channel.Messages)
	if err != nil {
		return err
	}
	plan.Messages += counted - channel.Messages
	channel.Messages = counted
	// What a bridge has brought or sent already comes as itself: a channel
	// joined to Slack for a while is merged with its export, not doubled.
	bridged, err := data.BridgedHere(ctx, made.PK)
	if err != nil {
		return err
	}
	for _, day := range export.Days(from) {
		// A day comes a run of its messages at a time, each put in before the
		// next is read: a busy channel's day is never held whole.
		if err := export.MessagesIn(day, func(messages []slackexport.Message) error {
			messages = slices.DeleteFunc(messages, func(message slackexport.Message) bool { _, here := bridged[message.TS]; return here })
			for at := range messages {
				if local, here := bridged[messages[at].ThreadTS]; here {
					messages[at].ThreadTS = store.TS(local)
				}
			}
			if err := imports.writers(ctx, data, *one, messages, carry); err != nil {
				return err
			}
			added := 0
			return inTurnsEnding(ctx, data, len(messages), func(writer *store.Writer, at int) error {
				message := messages[at]
				old, ok := carry.message(made.PK, message)
				if !ok {
					return nil
				}
				old.Job = one.ID
				fresh, err := writer.Old(old)
				if err != nil {
					return err
				}
				// What an earlier run brought counts as what this one brings:
				// threads and where people read are settled from the whole
				// conversation, so a run gone on with ends as one that never
				// stopped.
				newest = max(newest, old.TS)
				if old.ThreadTS != 0 {
					threads[old.ThreadTS] = true
				}
				if !fresh {
					// Changed on Slack since an earlier export was brought.
					return writer.RenewOld(old)
				}
				added++
				for _, file := range message.Files {
					if _, _, err := shareOld(writer, one.Org, file, made.PK, old, carry); err != nil {
						return err
					}
				}
				return nil
			}, func(writer *store.Writer) error {
				if added == 0 {
					return nil
				}
				return writer.CountBrought(one.ID, channel.ID, added)
			}, func() error {
				channel.Messages += added
				plan.Messages += added
				if imports.kept != nil {
					imports.kept(added)
				}
				added = 0
				if time.Since(told) > 2*time.Second {
					told = time.Now()
					return imports.web.keepImport(ctx, data, one, *plan)
				}
				return nil
			})
		}); err != nil {
			return err
		}
	}
	// A thread is settled on its own: a conversation's thousands of them
	// would hold the file as long as all of its messages together.
	settled := slices.Sorted(maps.Keys(threads))
	if err := inTurns(ctx, data, len(settled), func(writer *store.Writer, at int) error {
		return writer.SettleOldThreads(made.PK, settled[at:at+1])
	}, nil); err != nil {
		return err
	}
	return data.Write(ctx, func(writer *store.Writer) error {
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
