package messenger

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"

	"leafen.org/leafen/internal/messenger/realtime"
	"leafen.org/leafen/internal/messenger/slackapi"
	"leafen.org/leafen/internal/messenger/store"
)

// A workspace's domain, the name of its address (/messenger/<domain>) as
// Slack's workspace URL: changed by its administrators, taken there.

// reservedDomains are names a workspace's domain can't take: the messenger's
// own addresses under /messenger/ (messenger.go, the screens' address.ts),
// which a domain is the first part of.
var reservedDomains = []string{"actions", "admin", "api", "app", "apps", "archives", "assets", "audit", "canvases", "client", "discovery", "docs",
	"emoji", "exports", "files", "files-pub", "huddle", "lists", "oauth", "photos", "platform", "rtm", "services", "shortcuts", "socket",
	"triggers", "upload", "workflow-answers", "workspace-exports"}

// domainSet gives a workspace a new domain, the name of its address
// (/messenger/<domain>, workspaceAddress) as Slack's workspace URL: the old
// one leads to it while no other workspace takes it.
func (w *web) domainSet(ctx context.Context, call *slackapi.Call) (slackapi.Result, error) {
	me, err := w.adminOf(ctx, call)
	if err != nil {
		return nil, err
	}
	domain := strings.ToLower(strings.TrimSpace(arg(call, "domain")))
	if domain == me.workspace.Domain {
		return slackapi.Result{"domain": domain}, nil
	}
	if !domainRule.MatchString(domain) || slices.Contains(reservedDomains, domain) {
		return nil, slackapi.Refuse("invalid_domain")
	}
	if taken, err := me.data.DomainTaken(ctx, domain); err != nil {
		return nil, err
	} else if taken {
		return nil, slackapi.Refuse("domain_taken")
	}
	old := me.workspace.Domain
	if err := me.data.Write(ctx, func(writer *store.Writer) error {
		if err := writer.SetWorkspaceDomain(me.workspace.ID, old, domain); err != nil {
			return err
		}
		return w.audit(writer, me, "domain_changed", map[string]any{"type": "workspace", "workspace": map[string]any{"id": me.workspace.ID, "name": me.workspace.Name, "domain": domain}},
			map[string]any{"previous_value": old, "new_value": domain})
	}); err != nil {
		return nil, err
	}
	w.people.forgetAll()
	w.sendToWorkspace(ctx, me, realtime.Event{"type": "team_domain_change", "url": w.workspaceURL(domain), "domain": domain, placesKey: []string{me.workspace.ID}})
	return slackapi.Result{"domain": domain}, nil
}

// workspaceURL is a workspace's address by its domain, on the server's own
// origin.
func (w *web) workspaceURL(domain string) string {
	return w.origin() + Prefix + domain
}

// serveDomain takes a workspace's address, /messenger/<domain>, to the
// workspace, as Slack's workspace URL opens it — its old domain too, while no
// other has taken it; what is not a domain's is the screens' (next).
func (w *web) serveDomain(next http.Handler) http.HandlerFunc {
	return func(response http.ResponseWriter, request *http.Request) {
		domain, data := request.PathValue("domain"), w.service.Data()
		if (request.Method == http.MethodGet || request.Method == http.MethodHead) && data != nil && domainRule.MatchString(domain) {
			if id, err := data.WorkspaceAtDomain(request.Context(), domain); err == nil && id != "" {
				http.Redirect(response, request, Prefix+"client/"+id, http.StatusFound)
				return
			}
		}
		next.ServeHTTP(response, request)
	}
}

// workspaceSettings is what an agent asks before it changes the settings:
// each it names, with its new value.
func (asked *question) workspaceSettings() error {
	if err := asked.administers(); err != nil {
		return err
	}
	given := map[string]any{}
	if _, err := structured(asked.call, "settings", &given); err != nil {
		return slackapi.Refuse("invalid_arguments")
	}
	asked.to = quoted(asked.me.workspace.Name)
	for _, name := range slices.Sorted(maps.Keys(given)) {
		value, _ := json.Marshal(given[name])
		asked.sent = append(asked.sent, short(name+": "+string(value), 120))
	}
	return nil
}

// workspaceDomain is what an agent asks before it changes the workspace's
// URL: the new one.
func (asked *question) workspaceDomain() error {
	if err := asked.administers(); err != nil {
		return err
	}
	asked.to = quoted(asked.me.workspace.Name)
	asked.add("새 URL: %s", "The new URL: %s", asked.web.workspaceURL(strings.ToLower(arg(asked.call, "domain"))))
	return nil
}
