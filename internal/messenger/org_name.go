package messenger

import (
	"context"

	"leafen.org/leafen/internal/messenger/store"
)

// orgName is what an organization is called wherever the messenger names
// it — its people's switcher, the head of their sidebar while they are in
// more than one workspace, team.info's enterprise_name and what apps are
// told: the server's own name (account.Checks.ServerName), as every service
// and the documents' start screen call it — the name its administrator gave
// it, else the friendly alias the server was made with, as a person reading
// language reads it ("" for no one in particular) — a server holding one
// organization, as a Slack Grid is one company. Renaming the server renames
// it: the two are one name, kept by the server. A messenger run without the
// server's checks calls it by the name it was made with.
func (w *web) orgName(ctx context.Context, data *store.Store, org, language string) (string, error) {
	if w.checks.ServerName != nil {
		name, _, err := w.checks.ServerName(ctx, language)
		return name, err
	}
	return data.OrganizationName(ctx, org)
}

// readerLanguage is the language the caller reads Leafen in, as the server
// says it ("" where it can't): what names the server in every language
// takes, beside callerLanguage's Korean or English for the messenger's own
// lines.
func (w *web) readerLanguage(ctx context.Context, me caller) string {
	if w.service.language == nil {
		return ""
	}
	// dropped read: a name's language only; unread, the alias in English.
	said, _ := w.service.language(ctx, me.account.UserID)
	return said
}

// orgNamed is the caller's organization's name for what an app is told,
// their workspace's when it can't be read: a name in a payload is not worth
// failing what the person did.
func (w *web) orgNamed(ctx context.Context, me caller) string {
	if name, err := w.orgName(ctx, me.data, me.workspace.Org, ""); err == nil && name != "" {
		return name
	}
	return me.workspace.Name
}
