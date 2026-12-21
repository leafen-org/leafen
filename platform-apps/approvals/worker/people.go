//go:build wasip1

package main

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Who is in a workspace and what a page holds, by the pages' API as the
// person at the app: they choose only among people they may see, and what
// they can't read the app can't.

const pagesAPI = "/api/leafen/v1"

type place struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type member struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	email string
}

type memberList struct {
	CurrentMember struct {
		Role       string `json:"role"`
		Restricted bool   `json:"restricted"`
	} `json:"currentMember"`
	Members []struct {
		UserID      string `json:"userId"`
		DisplayName string `json:"displayName"`
		Email       string `json:"email"`
		App         bool   `json:"app"`
	} `json:"members"`
	AuthorityRevision int     `json:"authorityRevision"`
	NextCursor        *string `json:"nextCursor"`
}

func readMembers(workspace, query string) (memberList, error) {
	list := memberList{}
	answer, err := get(pagesAPI + "/workspaces/" + url.PathEscape(workspace) + "/members" + query)
	if err != nil {
		return list, err
	}
	if answer.Status >= 300 {
		return list, fmt.Errorf("the people of the workspace answered %d", answer.Status)
	}
	err = json.Unmarshal(answer.Body, &list)
	return list, err
}

// isMember says whether the person is a member of a workspace in full, as
// one who sees its requests is: no guest, nobody kept to some of its pages.
func isMember(workspace string) bool {
	list, err := readMembers(workspace, "?limit=1")
	return err == nil && !list.CurrentMember.Restricted && (list.CurrentMember.Role == "owner" || list.CurrentMember.Role == "member")
}

// peopleOf are the workspace's people a request may go to, by name, those
// text finds: no app's account and not the person themselves, and only who
// may use the app. more says others follow.
func peopleOf(workspace, me, text, language string) (people []member, more bool, err error) {
	query := url.Values{"sort": {"user"}, "limit": {"100"}, "locale": {language}}
	if text != "" {
		query.Set("q", text)
	}
	list, err := readMembers(workspace, "?"+query.Encode())
	if err != nil {
		return nil, false, err
	}
	ids := []string{}
	for _, each := range list.Members {
		if !each.App && each.UserID != me {
			ids = append(ids, each.UserID)
			people = append(people, member{ID: each.UserID, Name: each.DisplayName, email: each.Email})
		}
	}
	may, err := mayUse(ids...)
	if err != nil {
		return nil, false, err
	}
	open := make([]member, 0, len(people))
	for _, each := range people {
		if may[each.ID] {
			open = append(open, each)
		}
	}
	return open, list.NextCursor != nil && *list.NextCursor != "", nil
}

// memberOf finds one of a workspace's people by id: among those of the name
// they are known by, else through them all.
func memberOf(workspace, id, name string) (member, bool, error) {
	if name != "" {
		list, err := readMembers(workspace, "?"+url.Values{"sort": {"user"}, "limit": {"100"}, "q": {name}}.Encode())
		if err != nil {
			return member{}, false, err
		}
		for _, each := range list.Members {
			if each.UserID == id && !each.App {
				return member{ID: id, Name: each.DisplayName}, true, nil
			}
		}
	}
	for cursor, revision := "", 0; ; {
		query := "?limit=1000"
		if cursor != "" {
			query += fmt.Sprintf("&cursor=%s&authorityRevision=%d", url.QueryEscape(cursor), revision)
		}
		list, err := readMembers(workspace, query)
		if err != nil {
			return member{}, false, err
		}
		for _, each := range list.Members {
			if each.UserID == id && !each.App {
				return member{ID: id, Name: each.DisplayName}, true, nil
			}
		}
		if list.NextCursor == nil || *list.NextCursor == "" || *list.NextCursor == cursor {
			return member{}, false, nil
		}
		cursor, revision = *list.NextCursor, list.AuthorityRevision
	}
}

// leftOf are those of sought — people by the name a request was sent to
// them under — who are no longer among a workspace's people, found within
// looks requests of them: one or two each by their name, the rest by going
// through the workspace's people once. It answers who left, how many
// requests it made, and whether the looks ran out before it was through; a
// workspace whose people couldn't be read, or weren't all reached within
// looks, has nobody said to have left.
func leftOf(workspace string, sought map[string]string, looks int) (map[string]bool, int, bool) {
	used, rest := 0, map[string]bool{}
	for id, name := range sought {
		if name == "" || len(sought) > 2 {
			rest[id] = true
			continue
		}
		if used >= looks {
			return map[string]bool{}, used, true
		}
		used++
		list, err := readMembers(workspace, "?"+url.Values{"sort": {"user"}, "limit": {"100"}, "q": {name}}.Encode())
		if err != nil {
			return map[string]bool{}, used, false
		}
		if !slices.ContainsFunc(list.Members, func(each struct {
			UserID      string `json:"userId"`
			DisplayName string `json:"displayName"`
			Email       string `json:"email"`
			App         bool   `json:"app"`
		}) bool {
			return each.UserID == id && !each.App
		}) {
			rest[id] = true
		}
	}
	for cursor, revision := "", 0; len(rest) > 0; {
		if used >= looks {
			return map[string]bool{}, used, true
		}
		query := "?limit=1000"
		if cursor != "" {
			query += fmt.Sprintf("&cursor=%s&authorityRevision=%d", url.QueryEscape(cursor), revision)
		}
		used++
		list, err := readMembers(workspace, query)
		if err != nil {
			return map[string]bool{}, used, false
		}
		for _, each := range list.Members {
			if !each.App {
				delete(rest, each.UserID)
			}
		}
		if list.NextCursor == nil || *list.NextCursor == "" || *list.NextCursor == cursor {
			break
		}
		cursor, revision = *list.NextCursor, list.AuthorityRevision
	}
	return rest, used, false
}

// pageIDPattern is a page's id, or a database row's: the page a request
// links to is checked here alone.
var pageIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,255}$`)

// pageFacts is what a request about a page takes from it, as its person
// reads it: its title, its amount — a number of its named as one, or its
// only one shown as money —, the currency that is in, and the one person a
// property named as the approver holds.
type pageFacts struct {
	Workspace string   `json:"workspace"`
	Title     string   `json:"title"`
	Amount    *float64 `json:"amount"`
	Currency  string   `json:"currency"`
	Approver  string   `json:"approver"`
}

var (
	amountNames   = regexp.MustCompile(`(?i)금액|합계|총액|결제|amount|total|price|cost`)
	approverNames = regexp.MustCompile(`(?i)결재자|승인자|approver`)
)

// currencies are the currency each number format of the pages shows.
var currencies = map[string]string{
	"dollar": "USD", "australian_dollar": "AUD", "canadian_dollar": "CAD", "singapore_dollar": "SGD", "euro": "EUR",
	"pound": "GBP", "yen": "JPY", "ruble": "RUB", "rupee": "INR", "won": "KRW", "yuan": "CNY", "real": "BRL", "lira": "TRY",
	"rupiah": "IDR", "franc": "CHF", "hong_kong_dollar": "HKD", "new_zealand_dollar": "NZD", "krona": "SEK",
	"norwegian_krone": "NOK", "mexican_peso": "MXN", "rand": "ZAR", "new_taiwan_dollar": "TWD", "danish_krone": "DKK",
	"zloty": "PLN", "baht": "THB", "forint": "HUF", "koruna": "CZK", "shekel": "ILS", "chilean_peso": "CLP",
	"philippine_peso": "PHP", "dirham": "AED", "colombian_peso": "COP", "riyal": "SAR", "ringgit": "MYR", "leu": "RON",
	"argentine_peso": "ARS", "uruguayan_peso": "UYU", "peruvian_sol": "PEN", "vietnamese_dong": "VND",
	"pakistani_rupee": "PKR", "nigerian_naira": "NGN", "bitcoin": "BTC",
}

var plainNumbers = map[string]bool{"": true, "number": true, "number_with_commas": true, "comma": true, "percent": true}

// readPage reads a page or a database row; found is false for one the
// person can't read.
func readPage(id string) (facts pageFacts, found bool, err error) {
	answer, err := get(pagesAPI + "/database-rows/" + url.PathEscape(id) + "/page?limit=1")
	if err != nil {
		return facts, false, err
	}
	if answer.Status < 300 {
		return rowFacts(answer.Body)
	}
	if answer, err = get(pagesAPI + "/pages/" + url.PathEscape(id)); err != nil || answer.Status >= 300 {
		return facts, false, err
	}
	page := struct {
		WorkspaceID string `json:"workspaceId"`
		Title       string `json:"title"`
	}{}
	err = json.Unmarshal(answer.Body, &page)
	return pageFacts{Workspace: page.WorkspaceID, Title: page.Title}, err == nil, err
}

func rowFacts(body json.RawMessage) (facts pageFacts, found bool, err error) {
	read := struct {
		WorkspaceID string `json:"workspaceId"`
		Row         struct {
			Values map[string]struct {
				Value json.RawMessage `json:"value"`
			} `json:"values"`
		} `json:"row"`
		Properties []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Type   string `json:"type"`
			Config struct {
				NumberFormat string `json:"numberFormat"`
			} `json:"config"`
		} `json:"properties"`
	}{}
	if err := json.Unmarshal(body, &read); err != nil {
		return facts, false, err
	}
	facts.Workspace = read.WorkspaceID
	var moneys []float64
	money, named, approvers := "", false, [][]string{}
	for _, property := range read.Properties {
		value := read.Row.Values[property.ID].Value
		switch property.Type {
		case "title":
			_ = json.Unmarshal(value, &facts.Title)
		case "number":
			format, amount := property.Config.NumberFormat, (*float64)(nil)
			_ = json.Unmarshal(value, &amount)
			switch {
			// The amount's currency, though it be empty now.
			case amountNames.MatchString(property.Name) && !named:
				named, facts.Amount, facts.Currency = true, amount, currencies[format]
			case amount != nil && !plainNumbers[format]:
				moneys, money = append(moneys, *amount), currencies[format]
			}
		case "person":
			people := []string{}
			if approverNames.MatchString(property.Name) && json.Unmarshal(value, &people) == nil && len(people) == 1 {
				approvers = append(approvers, people)
			}
		}
	}
	if !named && len(moneys) == 1 {
		facts.Amount, facts.Currency = &moneys[0], money
	}
	if len(approvers) == 1 {
		facts.Approver = approvers[0][0]
	}
	facts.Title = strings.TrimSpace(facts.Title)
	return facts, true, nil
}
