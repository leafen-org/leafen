package messenger

import (
	"context"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/appdoc"
	"leafen.org/leafen/internal/messenger/store"
)

// saveApp keeps an app as its manifest says it. One that stops being an
// agent keeps what it said of itself as one, which its settings bring back
// as it is switched on again (keptAgent).
func (w *web) saveApp(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest) error {
	kept, err := json.Marshal(manifest)
	if err != nil {
		return err
	}
	was, agent, fresh := appdoc.Manifest{}, []byte(nil), app.Manifest == ""
	if !fresh && json.Unmarshal([]byte(app.Manifest), &was) == nil && was.Features.Agent != nil && manifest.Features.Agent == nil {
		if agent, err = json.Marshal(was.Features.Agent); err != nil {
			return err
		}
	}
	app.Name, app.Manifest, app.Socket, app.UpdatedAt = strings.TrimSpace(manifest.Display.Name), string(kept), manifest.Settings.Socket, w.now().Unix()
	commands, shortcuts := []store.SlashCommand{}, []store.Shortcut{}
	for _, one := range manifest.Features.Commands {
		commands = append(commands, store.SlashCommand{Command: one.Command, URL: one.URL, Description: one.Description, UsageHint: one.UsageHint, Escapes: one.Escapes})
	}
	for _, one := range manifest.Features.Shortcuts {
		shortcuts = append(shortcuts, store.Shortcut{Callback: one.Callback, Kind: one.Type, Name: one.Name, Description: one.Description})
	}
	installations, err := me.data.Installations(ctx, app.Org, app.ID)
	if err != nil {
		return err
	}
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		for _, one := range installations {
			if one.BotUser != 0 {
				if err := writer.NameBot(one.BotUser, app.Org, manifest.BotName(), w.now()); err != nil {
					return err
				}
			}
		}
		if agent != nil {
			if err := writer.KeepAgent(app.ID, string(agent), app.UpdatedAt); err != nil {
				return err
			}
		}
		if err := writer.SaveApp(app, commands, shortcuts); err != nil {
			return err
		}
		if fresh {
			return w.auditApp(writer, me, app, "app_manifest_created", map[string]any{"addresses": tellsAt(manifest)})
		}
		if changes, changed := manifestChanges(was, manifest); changed {
			return w.auditApp(writer, me, app, "app_manifest_updated", changes)
		}
		return nil
	}); err != nil {
		return err
	}
	if err := w.triggersAnew(ctx, me.data, app, manifest); err != nil {
		return err
	}
	w.apps.forget()
	if !app.Socket {
		w.apps.dropSockets(app.ID, "link_disabled")
	}
	for _, one := range installations {
		if one.BotUser != 0 {
			if _, err := w.personChanged(ctx, me, one.BotUser); err != nil {
				return err
			}
		}
	}
	return w.appsChanged(ctx, me)
}

// keptAgent adds to an app as whoever looks after it reads it what it said of
// itself as an agent before it was switched off as one, while it is none.
func keptAgent(ctx context.Context, me caller, app store.App, manifest appdoc.Manifest, object *appObjectWire) error {
	if manifest.Features.Agent != nil {
		return nil
	}
	view, err := me.data.KeptAgent(ctx, app.ID)
	if view != "" {
		object.KeptAgentView = json.RawMessage(view)
	}
	return err
}
