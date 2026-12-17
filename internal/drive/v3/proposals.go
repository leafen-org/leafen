package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"

	"leafen.org/leafen/internal/account"
)

// Access requests, in Google's accessproposals' shape. Google's API reads
// and answers them; a request is made from the "you need access" page, or
// from the share dialog of someone who may only read the item and asks its
// owner to share it with others — which here is Leafen's POST on the same
// collection.

type proposalInput struct {
	Role    string `json:"role"`
	Message string `json:"message"`
	// Recipients are whom the item is to be shared with; none is whoever asks.
	Recipients []struct {
		EmailAddress string `json:"emailAddress"`
		GroupID      string `json:"groupId"`
	} `json:"recipients"`
}

// proposal is a request as it is kept: who asks, for what role, and for whom
// when it isn't themselves — an account, someone at an address, or a group.
type proposal struct {
	id, fileID, role, message, created       string
	requester, requesterName, requesterEmail string
	recipient, recipientName                 string
	address, groupID, groupName              string
	resolved                                 bool
}

// forWhom is whom a request asks for as people read it, "" for who asks.
func (p proposal) forWhom() string {
	for _, name := range []string{p.groupName, p.recipientName, p.address, p.groupID} {
		if name != "" {
			return name
		}
	}
	return ""
}

const proposalSelect = `SELECT a.id, a.file_id, a.role, a.message, a.created_time, a.requester_id,
	COALESCE(m.display_name, ''), COALESCE(m.email_address, ''), COALESCE(a.recipient_id, ''), COALESCE(a.recipient_address, ''),
	COALESCE(a.recipient_group, ''), a.resolved_time IS NOT NULL
	FROM access_proposals a LEFT JOIN members m ON m.user_id = a.requester_id`

func scanProposal(row scanner) (proposal, error) {
	var p proposal
	err := row.Scan(&p.id, &p.fileID, &p.role, &p.message, &p.created, &p.requester, &p.requesterName, &p.requesterEmail,
		&p.recipient, &p.address, &p.groupID, &p.resolved)
	return p, err
}

// nameRecipient fills in the name of the account or the group a request is for.
func (api *API) nameRecipient(ctx context.Context, p *proposal) error {
	if p.groupID != "" && api.checks.CompanyGroups != nil {
		groups, err := api.checks.CompanyGroups(ctx)
		for _, group := range groups {
			if group.ID == p.groupID {
				p.groupName = group.Name
			}
		}
		return err
	}
	if p.recipient != "" && api.checks.Accounts != nil {
		accounts, err := api.checks.Accounts(ctx, account.AccountsWanted{IDs: []string{p.recipient}, Most: 1})
		for _, each := range accounts {
			p.recipientName, p.address = each.Name, each.Email
		}
		return err
	}
	return nil
}

func (api *API) loadProposal(ctx context.Context, q querier, id string) (proposal, error) {
	p, err := scanProposal(q.QueryRowContext(ctx, proposalSelect+` WHERE a.id = ?`, id))
	if err != nil {
		return p, err
	}
	return p, api.nameRecipient(ctx, &p)
}

// resource is the request as the API's access proposal
// (contracts/drive-access-proposals-wire.json).
func (p proposal) resource() accessProposalWire {
	resource := accessProposalWire{FileID: p.fileID, ProposalID: p.id, RequesterEmailAddress: p.requesterEmail,
		RequesterDisplayName: p.requesterName, RolesAndViews: []accessProposalRoleAndViewWire{{Role: p.role}},
		RequestMessage: p.message, CreateTime: p.created, RecipientEmailAddress: p.requesterEmail}
	if whom := p.forWhom(); whom != "" {
		resource.RecipientEmailAddress, resource.RecipientDisplayName, resource.RecipientGroupID = p.address, whom, p.groupID
	}
	return resource
}

// requestAccess makes a request for access to an item: the person's own, to
// one they can't open or can open with less than they ask, or for others, to
// one they can open themselves.
func (api *API) requestAccess(response http.ResponseWriter, request *http.Request, person member) {
	var wanted proposalInput
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	if wanted.Role == "" {
		wanted.Role = "reader"
	}
	if !grantable[wanted.Role] {
		writeInvalid(response, "Invalid value for role: "+wanted.Role)
		return
	}
	if len(wanted.Recipients) > 100 {
		writeInvalid(response, "A request is for up to 100 people at once.")
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	made, err := api.ask(ctx, tx, person, id, wanted)
	if !api.answerRefused(response, id, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	api.tellRequests(ctx, person, id, made)
	writeFields(response, "*", createAccessProposalResponseWire{FileID: id, ProposalID: made[0], ProposalIDs: made})
}

func (api *API) ask(ctx context.Context, q querier, person member, id string, wanted proposalInput) ([]string, error) {
	item, err := loadFile(ctx, q, person, id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	role, err := api.role(ctx, q, person, item)
	if err != nil {
		return nil, err
	}
	if shut, err := api.shutFrom(ctx, q, person, item.Owner.String); err != nil || shut {
		if err == nil {
			err = errNotFound
		}
		return nil, err
	}
	asked := []proposal{}
	if len(wanted.Recipients) == 0 {
		if atLeast(role, wanted.Role) {
			return nil, invalid("The user already has this access.")
		}
		asked = append(asked, proposal{})
	} else if role == "" {
		// Only someone who sees the item asks for others to.
		return nil, errNotFound
	}
	for _, given := range wanted.Recipients {
		address := strings.TrimSpace(given.EmailAddress)
		switch {
		case given.GroupID != "":
			group, err := api.groupFor(ctx, person, given.GroupID)
			if err != nil {
				return nil, err
			}
			asked = append(asked, proposal{groupID: group.ID})
		case strings.Contains(address, "@"):
			asked = append(asked, proposal{address: strings.ToLower(address)})
		default:
			// Someone picked from the people the drive suggests.
			reached, known, err := api.personFor(ctx, person, address)
			if err != nil {
				return nil, err
			}
			if !known {
				return nil, invalid("A recipient needs an emailAddress, the ID of someone in the directory, or a groupId.")
			}
			asked = append(asked, proposal{recipient: reached})
		}
	}
	people, err := api.keepers(ctx, q, item)
	if err != nil {
		return nil, err
	}
	message := strings.TrimSpace(wanted.Message)
	made := make([]string, 0, len(asked))
	for _, one := range asked {
		one.id = NewID()
		// Asked again, it takes the place of the one still waiting, which ends with no answer, as the original's.
		if _, err := q.ExecContext(ctx, `UPDATE access_proposals SET resolved_time = ? WHERE file_id = ? AND requester_id = ?
			AND resolved_time IS NULL AND COALESCE(recipient_id, '') = ? AND COALESCE(recipient_address, '') = ? AND COALESCE(recipient_group, '') = ?`,
			Now(), item.ID, person.UserID, one.recipient, one.address, one.groupID); err != nil {
			return nil, err
		}
		if _, err := q.ExecContext(ctx, `INSERT INTO access_proposals (id, file_id, requester_id, role, message, created_time, recipient_id, recipient_address, recipient_group)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, one.id, item.ID, person.UserID, wanted.Role, message, Now(), nilIfEmpty(one.recipient), nilIfEmpty(one.address),
			nilIfEmpty(one.groupID)); err != nil {
			return nil, err
		}
		for _, keeper := range people {
			if err := tell(ctx, q, notice{user: keeper, kind: "accessRequest", file: item.ID, actor: person.UserID, role: wanted.Role, message: message, ref: one.id}); err != nil {
				return nil, err
			}
		}
		made = append(made, one.id)
	}
	return made, nil
}

// listProposals answers accessproposals.list: the open requests for an item,
// to those who may share it.
func (api *API) listProposals(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx := request.Context()
	db := api.store.DB()
	item, role, err := api.find(ctx, db, person, id, "reader")
	if err == nil && !mayShare(item, role) {
		err = errInsufficient
	}
	if !api.answerFind(response, id, err) {
		return
	}
	rows, err := db.QueryContext(ctx, proposalSelect+` WHERE a.file_id = ? AND a.resolved_time IS NULL ORDER BY a.created_time`, item.ID)
	if err != nil {
		writeBackendError(response)
		return
	}
	var all []proposal
	for rows.Next() {
		one, err := scanProposal(rows)
		if err != nil {
			rows.Close()
			writeBackendError(response)
			return
		}
		all = append(all, one)
	}
	rows.Close()
	answer := listAccessProposalsResponseWire{AccessProposals: make([]accessProposalWire, 0, len(all))}
	for _, one := range all {
		if err := api.nameRecipient(ctx, &one); err != nil {
			writeBackendError(response)
			return
		}
		answer.AccessProposals = append(answer.AccessProposals, one.resource())
	}
	writeFields(response, "*", answer)
}

// getProposal answers accessproposals.get: one open request for an item, to
// those who may share it.
func (api *API) getProposal(response http.ResponseWriter, request *http.Request, person member) {
	id := request.PathValue("fileId")
	ctx, db := request.Context(), api.store.DB()
	item, role, err := api.find(ctx, db, person, id, "reader")
	if err == nil && !mayShare(item, role) {
		err = errInsufficient
	}
	if !api.answerFind(response, id, err) {
		return
	}
	one, err := scanProposal(db.QueryRowContext(ctx, proposalSelect+` WHERE a.file_id = ? AND a.id = ? AND a.resolved_time IS NULL`, item.ID, request.PathValue("proposalId")))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(response, http.StatusNotFound, "notFound", "Access proposal not found: "+request.PathValue("proposalId"))
		return
	}
	if err == nil {
		err = api.nameRecipient(ctx, &one)
	}
	if err != nil {
		writeBackendError(response)
		return
	}
	fields := request.URL.Query().Get("fields")
	if fields == "" {
		fields = "*"
	}
	writeFields(response, fields, one.resource())
}

// resolution is how a request is answered.
type resolution struct {
	Role   []string `json:"role"`
	Action string   `json:"action"`
	// Whether the requester is told, as they are unless said otherwise, and
	// Leafen's words to them.
	SendNotification *bool  `json:"sendNotification"`
	Message          string `json:"leafenMessage"`
	// WarnOutside asks to be warned first when it would share the item
	// outside the organization (permissionInput.warn).
	WarnOutside bool `json:"leafenWarnOutside"`
}

func (wanted resolution) tells() bool {
	return wanted.SendNotification == nil || *wanted.SendNotification
}

// resolveProposal answers accessproposals.resolve
// (POST …/accessproposals/{proposalId}:resolve): grant the access asked, or
// a role chosen instead, or deny it. A route's segment is matched whole, so
// it is routed as …/{proposalId} and reads the ":resolve" itself.
func (api *API) resolveProposal(response http.ResponseWriter, request *http.Request, person member) {
	proposal, ok := strings.CutSuffix(request.PathValue("proposalId"), ":resolve")
	if !ok {
		writeError(response, http.StatusNotFound, "notFound", "Not Found")
		return
	}
	var wanted resolution
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	id := request.PathValue("fileId")
	ctx := request.Context()
	tx, err := api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		writeBackendError(response)
		return
	}
	defer tx.Rollback()
	if !api.answerRefused(response, id, api.resolveOn(ctx, tx, person, id, proposal, wanted)) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{})
}

// resolveOn grants or denies an open request for the item id names.
func (api *API) resolveOn(ctx context.Context, q querier, person member, id, proposalID string, wanted resolution) error {
	item, role, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return err
	}
	asked, err := api.loadProposal(ctx, q, proposalID)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (asked.resolved || asked.fileID != item.ID) {
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Access proposal not found: " + proposalID + "."}
	}
	if err != nil {
		return err
	}
	outcome, message := "denied", strings.TrimSpace(wanted.Message)
	switch wanted.Action {
	case "ACCEPT":
		given := permissionInput{Type: "user", Role: asked.role, EmailAddress: asked.requesterEmail, account: asked.requester, notify: wanted.tells(), message: message, warn: wanted.WarnOutside}
		if len(wanted.Role) > 0 {
			given.Role = wanted.Role[0]
		}
		switch {
		case asked.groupID != "":
			given.Type, given.EmailAddress, given.account, given.GroupID = "group", "", "", asked.groupID
		case asked.recipient != "":
			given.EmailAddress, given.account = asked.address, asked.recipient
		case asked.address != "":
			given.EmailAddress, given.account = asked.address, ""
		}
		if _, err := api.grant(ctx, q, person, item, role, given, false, false); err != nil {
			return err
		}
		outcome = "accepted"
	case "DENY":
		if !mayShare(item, role) {
			return forbidden("insufficientFilePermissions", "The user does not have sufficient permissions for this file.")
		}
		if wanted.tells() {
			if err := tell(ctx, q, notice{user: asked.requester, kind: "accessDenied", file: item.ID, actor: person.UserID, role: asked.role, message: message}); err != nil {
				return err
			}
		}
	default:
		return invalid("Invalid value for action: " + wanted.Action)
	}
	_, err = q.ExecContext(ctx, `UPDATE access_proposals SET resolved_time = ?, resolution = ? WHERE id = ?`, Now(), outcome, proposalID)
	return err
}
