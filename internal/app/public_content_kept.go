package app

import (
	"errors"
	"fmt"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a switch that keeps publishing off holds down. What was open to the
// web before stays as it was made, unread while the switch is on
// (authorizePublicVisibilityPages, authorizeFormDefinition), and opens again as
// it goes off. Whoever turns it off is told how many open then — a number
// alone, as some may be pages they can't open themselves: before, in the
// switch's own read (publicContentKept) and in the question an agent asks its
// person; and in the answer of the change (publicContentOpened). There are
// three such switches: the organization's sharing security, its DLP policy, and a
// teamspace's page security.

// publicBan is one of them.
type publicBan int

const (
	publicBanSharingSecurity publicBan = iota
	publicBanDLP
	publicBanTeamspace
)

// publicContentKeptByDLP is, for the organization module, how many open to
// the web again once the organization's DLP policy no longer blocks it.
func publicContentKeptByDLP(app core.App, organizationID string) (*int, error) {
	return publicContentKeptBy(app, publicBanDLP, organizationID, "")
}

// publicContentKeptBy counts the pages, databases and forms of an organization
// — or of one teamspace, by its own switch — that anyone could open were that
// switch alone off: none while another of the switches keeps them down too.
func publicContentKeptBy(app core.App, ban publicBan, organizationID, teamspaceID string) (*int, error) {
	return publicContentKeptIn(app, ban, keptPublicPlace{Organization: organizationID, Teamspace: teamspaceID})
}

// keptPublicPlace is where what is counted is: an organization, one teamspace
// of it, or the pages a JSON array names.
type keptPublicPlace struct{ Organization, Teamspace, Pages string }

func (place keptPublicPlace) params() dbx.Params {
	return dbx.Params{"organizationId": place.Organization, "teamspaceId": place.Teamspace, "pages": place.Pages}
}

func publicContentKeptIn(app core.App, ban publicBan, place keptPublicPlace) (*int, error) {
	organizationID := place.Organization
	var err error
	if ban != publicBanSharingSecurity {
		err = enforceSharingSecurityPublicSharing(app, organizationID)
	}
	if err == nil && ban != publicBanDLP && organizationID != "" {
		err = enforceOrganizationDLPOutbound(app, organizationID, dlpOutboundPublicSharing)
	}
	if errors.Is(err, errOrganizationSharingSecurityBlocked) || errors.Is(err, errDLPPolicyBlocked) {
		return pointer(0), nil
	}
	if err != nil {
		return nil, err
	}
	pages, err := countKeptPublicPages(app, place, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	forms, err := countKeptPublicForms(app, place)
	if err != nil {
		return nil, err
	}
	return pointer(pages + forms), nil
}

// sayPublicContentOpened has a key's call that still asks its person say how
// many its change, rehearsed, opens to the web again (askBeforeActing).
func sayPublicContentOpened(event *core.RequestEvent, opened *int) {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok && opened != nil {
		pending.publicOpened = *opened
	}
}

var (
	publicContentOpenedOne  = mcpWords{"웹에 공개해 둔 페이지나 폼 1개가 다시 열립니다.", "1 page or form that was published to the web opens again."}
	publicContentOpenedMany = mcpWords{"웹에 공개해 둔 페이지와 폼 %d개가 다시 열립니다.", "%d pages and forms that were published to the web open again."}
)

// publicContentOpens is how many the call still to be asked about opens to the
// web again, as its rehearsal found.
func publicContentOpens(event *core.RequestEvent) int {
	if pending, ok := event.Request.Context().Value(userKeyPendingAskKey{}).(*userKeyPendingAsk); ok {
		return pending.publicOpened
	}
	return 0
}

// publicContentOpenedLine says that many open again, in the language.
func publicContentOpenedLine(opened int, language string) string {
	if opened == 1 {
		return publicContentOpenedOne.in(language)
	}
	return fmt.Sprintf(publicContentOpenedMany.in(language), opened)
}

// keptPublicPageSQL is where a published page is of what is counted, its page
// row at page and its workspace's at workspace: of the organization, in no
// teamspace with a switch of its own on; of the one teamspace; or of the pages named.
const keptPublicPageSQL = `(CASE WHEN {:pages} <> '' THEN [[page]].[[id]] IN (SELECT [[value]] FROM json_each({:pages}))
	WHEN {:teamspaceId} <> '' THEN [[page]].[[teamspace_id]] = {:teamspaceId}
	ELSE [[workspace]].[[organization]] = {:organizationId} AND NOT EXISTS (SELECT 1 FROM {{leafen_teamspaces}} [[teamspace]]
		WHERE [[teamspace]].[[id]] = [[page]].[[teamspace_id]] AND [[teamspace]].[[disable_publishing]] = 1) END)`

// countKeptPublicPages counts the pages, and the databases published alone,
// with a web link or a site that opens them, each once: by the conditions
// authorizePublicSharePages and authorizePublicSitePages open one by.
func countKeptPublicPages(app core.App, place keptPublicPlace, now time.Time) (int, error) {
	rows := []struct {
		PageID      string `db:"page_id"`
		ContainerID string `db:"container_id"`
		ExpiresAt   string `db:"expires_at"`
	}{}
	if err := app.DB().NewQuery(`
		SELECT [[link]].[[root_page_id]] AS [[page_id]], [[link]].[[root_container_id]] AS [[container_id]],
			CASE WHEN [[site]].[[id]] IS NULL THEN [[link]].[[expires_at]] ELSE '' END AS [[expires_at]]
		FROM {{leafen_public_share_links}} [[link]]
		LEFT JOIN {{leafen_public_sites}} [[site]] ON [[site]].[[share_link_id]] = [[link]].[[id]] AND [[site]].[[published]] = 1
			AND [[site]].[[workspace_id]] = [[link]].[[workspace_id]] AND [[site]].[[root_page_id]] = [[link]].[[root_page_id]]
			AND [[site]].[[root_container_id]] = [[link]].[[root_container_id]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[link]].[[workspace_id]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[link]].[[root_page_id]] AND [[page]].[[workspace]] = [[link]].[[workspace_id]]
			AND [[page]].[[owner]] = [[workspace]].[[owner]] AND [[page]].[[notion_import_staging]] = 0
		WHERE [[link]].[[enabled]] = 1 AND ([[link]].[[web_enabled]] = 1 OR [[site]].[[id]] IS NOT NULL)
			AND ` + keptPublicPageSQL + ` AND ` + pageOutOfTrashPathSQL("[[page]].[[id]]")).
		Bind(place.params()).All(&rows); err != nil {
		return 0, err
	}
	counted := map[[2]string]bool{}
	for _, row := range rows {
		key := [2]string{row.PageID, row.ContainerID}
		if counted[key] || publicVisibilityExpired(row.ExpiresAt, now) {
			continue
		}
		if row.ContainerID != "" {
			if live, err := publicDatabaseRootLive(app, row.PageID, row.ContainerID); err != nil {
				return 0, err
			} else if !live {
				continue
			}
		}
		counted[key] = true
	}
	return len(counted), nil
}

// countKeptPublicForms counts the forms anyone with their link could answer.
func countKeptPublicForms(app core.App, place keptPublicPlace) (int, error) {
	links := []storedFormLink{}
	if err := app.DB().NewQuery(`
		SELECT [[form]].[[id]], [[form]].[[owner]], [[form]].[[workspace_id]], [[form]].[[page_id]], [[form]].[[data_source_id]], [[form]].[[view_id]],
			[[form]].[[token_digest]], [[form]].[[audience]], [[form]].[[enabled]], [[form]].[[submitter_access]], [[form]].[[created_by]],
			[[form]].[[created_at]], [[form]].[[updated_at]]
		FROM {{leafen_form_links}} [[form]]
		JOIN {{leafen_workspaces}} [[workspace]] ON [[workspace]].[[id]] = [[form]].[[workspace_id]]
		JOIN {{leafen_pages}} [[page]] ON [[page]].[[id]] = [[form]].[[page_id]]
		WHERE [[form]].[[enabled]] = 1 AND [[form]].[[audience]] = {:web} AND ` + keptPublicPageSQL + `
			AND ` + pageOutOfTrashPathSQL("[[page]].[[id]]")).
		Bind(place.params()).Bind(dbx.Params{"web": formAudienceWeb}).All(&links); err != nil {
		return 0, err
	}
	forms := 0
	for _, link := range links {
		opens, err := publicFormOpens(app, link)
		if err != nil {
			return 0, err
		} else if opens {
			forms++
		}
	}
	return forms, nil
}

// publicFormOpens says whether a form open to the web takes an answer, but for
// what keeps publishing off: one held for a moment does as soon as that ends.
func publicFormOpens(app core.App, link storedFormLink) (bool, error) {
	if gone, err := formGone(app, link); err != nil || gone {
		return false, err
	}
	_, err := formAnswerAuthority(app, link)
	held := (*formHeldError)(nil)
	switch {
	case err == nil, errors.As(err, &held):
		return true, nil
	case errors.Is(err, errFormNotFound):
		return false, nil
	}
	return false, err
}
