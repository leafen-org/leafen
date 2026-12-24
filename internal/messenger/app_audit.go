package messenger

import (
	"cmp"
	"context"
	"net/url"
	"reflect"
	"slices"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/store"
)

// What the audit log keeps of an app's settings changed, by the Audit Logs API's
// names where it has them: its manifest made and updated, with where the app is
// told things from then on, someone who looks after it added or taken away, and
// the app deleted; and, by the messenger's own names, the app taken over, its
// secrets renewed, an app-level token made or revoked, and all its OAuth tokens
// revoked. Never a
// secret, a token, nor the part of an address that may hold one.

func appEntity(app store.App) map[string]any {
	return map[string]any{"type": "app", "app": map[string]any{"id": app.ID, "name": app.Name}}
}

// auditApp writes what was done to an app.
func (w *web) auditApp(writer *store.Writer, me caller, app store.App, action string, details map[string]any) error {
	return w.audit(writer, me, action, appEntity(app), details)
}

// saidAddress is an address as the log keeps it: without who signs in to it, nor
// what is asked of it, either of which may be a secret.
func saidAddress(address string) string {
	at, err := url.Parse(address)
	if err != nil {
		return ""
	}
	at.User, at.RawQuery, at.Fragment = nil, "", ""
	return at.String()
}

// tellsAt are the addresses an app is told things at, by what they are for, as
// the manifest names each.
func tellsAt(manifest appdoc.Manifest) map[string]string {
	at := map[string]string{}
	keep := func(name, address string) {
		if address != "" {
			at[name] = saidAddress(address)
		}
	}
	keep("event_subscriptions", manifest.Settings.Events.URL)
	keep("interactivity", manifest.Settings.Interactivity.URL)
	keep("message_menu_options", manifest.Settings.Interactivity.Options)
	for _, command := range manifest.Features.Commands {
		keep(command.Command, command.URL)
	}
	return at
}

// manifestChanges says what of an app's manifest changed: the addresses it is
// told at from now on, whether it is told over a connection of its own instead,
// and the scopes and events it asks for besides; and that something did.
func manifestChanges(was, now appdoc.Manifest) (map[string]any, bool) {
	if reflect.DeepEqual(was, now) {
		return nil, false
	}
	details := map[string]any{}
	if before, after := tellsAt(was), tellsAt(now); !reflect.DeepEqual(before, after) {
		details["previous_addresses"], details["new_addresses"] = before, after
	}
	if was.Settings.Socket != now.Settings.Socket {
		details["socket_mode_enabled"] = now.Settings.Socket
	}
	more := func(name string, was, now []string) {
		if added := slices.DeleteFunc(slices.Clone(now), func(one string) bool { return slices.Contains(was, one) }); len(added) > 0 {
			details[name] = added
		}
	}
	more("bot_scopes_added", was.OAuth.Scopes.Bot, now.OAuth.Scopes.Bot)
	more("user_scopes_added", was.OAuth.Scopes.User, now.OAuth.Scopes.User)
	more("events_added", slices.Concat(was.Settings.Events.Bot, was.Settings.Events.User), slices.Concat(now.Settings.Events.Bot, now.Settings.Events.User))
	return details, true
}

// lookedAfterBy says who looks after an app from now on, and writes each who
// came to and each who no longer does; first, where given, asks again in the
// write whether it may, and says what else it writes.
func (w *web) lookedAfterBy(ctx context.Context, me caller, app store.App, users []int64, first func(*store.Writer) error) error {
	was, err := me.data.Collaborators(ctx, app.ID)
	if err != nil {
		return err
	}
	people, err := me.data.PeopleByPK(ctx, me.workspace, slices.Concat(was, users))
	if err != nil {
		return err
	}
	return me.data.Write(ctx, func(writer *store.Writer) error {
		if first != nil {
			if err := first(writer); err != nil {
				return err
			}
		}
		if err := writer.SetCollaborators(app.ID, users, w.now()); err != nil {
			return err
		}
		for _, one := range []struct {
			action    string
			from, not []int64
		}{{"app_collaborator_added", users, was}, {"app_collaborator_removed", was, users}} {
			for _, pk := range one.from {
				if slices.Contains(one.not, pk) {
					continue
				}
				person := people[pk]
				if err := w.auditApp(writer, me, app, one.action, map[string]any{"user_id": person.ID, "user_name": cmp.Or(person.Name(), person.ID)}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
