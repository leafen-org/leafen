package v3

import (
	"context"
	"net/http"
	"strings"
)

// Letters: mail one person writes to others about an item — to the people it
// is shared with, to a shared drive's members, or with its link to someone
// else, as Google's "send email" and "send link" do. It goes in the sender's
// name to people with an account here, the server's mail keeping its one
// sender, and to their Activity, as an account may have no address and a
// server may send no mail. It lets no one in: one who can't open the item
// asks for access from its link. Google's API has no such method; here it is Leafen's, beside
// the permissions.

type letterInput struct {
	// To are addresses, or the IDs of people the drive suggests (personFor).
	To      []string `json:"to"`
	GroupID []string `json:"groupIds"`
	Subject string   `json:"subject"`
	Message string   `json:"message"`
	// CopyToMe sends the sender one too.
	CopyToMe bool `json:"copyToMe"`
}

// mostLetters is how many people one letter goes to, as many as an item is
// shared with at most.
const mostLetters = 600

func (api *API) sendLetter(response http.ResponseWriter, request *http.Request, person member) {
	var wanted letterInput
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
	sent, missed, err := api.write(ctx, tx, person, id, wanted)
	if !api.answerRefused(response, id, err) {
		return
	}
	if err := tx.Commit(); err != nil {
		writeBackendError(response)
		return
	}
	writeJSON(response, http.StatusOK, map[string]any{"kind": "drive#letter", "sent": sent, "notSent": missed})
}

// write queues a letter for each person it goes to, answering how many and
// the addresses it can't go to: no account here has them.
func (api *API) write(ctx context.Context, q querier, person member, id string, wanted letterInput) (int, []string, error) {
	item, _, err := api.find(ctx, q, person, id, "reader")
	if err != nil {
		return 0, nil, err
	}
	people, missed := []string{}, []string{}
	for _, address := range wanted.To {
		reached, known, err := api.personFor(ctx, person, address)
		if err != nil {
			return 0, nil, err
		}
		if known {
			blocked, err := api.blockedBetween(ctx, q, person, reached)
			if err != nil {
				return 0, nil, err
			}
			known = !blocked
		}
		if !known {
			missed = append(missed, strings.TrimSpace(address))
			continue
		}
		people = append(people, reached)
	}
	for _, key := range wanted.GroupID {
		group, err := api.groupFor(ctx, person, key)
		if err != nil {
			return 0, nil, err
		}
		members, err := api.reachedBy(ctx, q, recipient{group: group.ID})
		if err != nil {
			return 0, nil, err
		}
		people = append(people, members...)
	}
	if len(people) > mostLetters {
		return 0, nil, invalid("A letter goes to up to 600 people.")
	}
	if len(people) == 0 && len(missed) > 0 {
		return 0, nil, about(invalid("None of these addresses has an account on this server."), missed...)
	}
	subject := strings.TrimSpace(wanted.Subject)
	if subject == "" {
		subject = item.Name
	}
	letter := notice{kind: "letter", file: item.ID, actor: person.UserID, subject: subject, message: strings.TrimSpace(wanted.Message)}
	sent := map[string]bool{person.UserID: true}
	for _, userID := range people {
		if sent[userID] {
			continue
		}
		sent[userID] = true
		letter.user = userID
		if err := tell(ctx, q, letter); err != nil {
			return 0, nil, err
		}
	}
	if wanted.CopyToMe {
		// tell keeps a notice from whoever caused it; a copy is asked for.
		letter.user, letter.actor = person.UserID, ""
		if err := tell(ctx, q, letter); err != nil {
			return 0, nil, err
		}
	}
	return len(sent) - 1, missed, nil
}
