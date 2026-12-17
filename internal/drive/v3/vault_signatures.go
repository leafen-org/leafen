package v3

import (
	"context"
	"encoding/json"
)

// fileSignatures are the electronic signatures asked of a file, as an export
// of a matter has them: the request, its signers with what each signed with,
// and what was done when — the rows they are kept as, of a file deleted for
// good those kept with it. A signed PDF carries its own trail; one that waits
// for signatures, was declined or canceled has it here alone.
type fileSignatures struct {
	Status  string            `json:"status,omitempty"`
	Places  []json.RawMessage `json:"places,omitempty"`
	Request []json.RawMessage `json:"request,omitempty"`
	Signers []json.RawMessage `json:"signers,omitempty"`
	Log     []json.RawMessage `json:"log,omitempty"`
	// People are the addresses of the accounts the rows name by ID.
	People map[string]string `json:"people,omitempty"`
}

// exportedSignatures reads them, nil for a file none was asked of.
func exportedSignatures(ctx context.Context, q querier, id string) (*fileSignatures, error) {
	found, people := &fileSignatures{}, map[string]bool{}
	for _, each := range []struct {
		table string
		into  *[]json.RawMessage
	}{{"signature_places", &found.Places}, {"signature_requests", &found.Request}, {"signature_signers", &found.Signers}, {"signature_log", &found.Log}} {
		row, err := rowAsJSON(ctx, q, each.table)
		if err != nil {
			return nil, err
		}
		rows, err := idsOf(ctx, q, `SELECT `+row+` FROM `+each.table+` t WHERE t.file_id = ?1
			UNION ALL SELECT kept FROM (SELECT kept FROM purged_rows WHERE file_id = ?1 AND source = '`+each.table+`' ORDER BY seq)`, id)
		if err != nil {
			return nil, err
		}
		for _, text := range rows {
			*each.into = append(*each.into, json.RawMessage(text))
			var named struct {
				Status    string `json:"status"`
				Requester string `json:"requester_id"`
				User      string `json:"user_id"`
			}
			if err := json.Unmarshal([]byte(text), &named); err != nil {
				return nil, err
			}
			if each.table == "signature_requests" {
				found.Status = named.Status
			}
			people[named.Requester], people[named.User] = true, true
		}
	}
	if len(found.Places)+len(found.Request)+len(found.Signers)+len(found.Log) == 0 {
		return nil, nil
	}
	delete(people, "")
	found.People = map[string]string{}
	for person := range people {
		address, err := idsOf(ctx, q, `SELECT COALESCE(NULLIF(email_address, ''), display_name) FROM members WHERE user_id = ?`, person)
		if err != nil {
			return nil, err
		}
		if len(address) > 0 {
			found.People[person] = address[0]
		}
	}
	return found, nil
}
