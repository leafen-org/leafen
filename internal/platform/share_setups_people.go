package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"leafen.org/leafen/internal/account"
)

// The people of this server in what an app shares: on its way out each is the
// role they go as, and none comes in (share_setups.go, share_setups_in.go). An
// account's ID is found wherever it stands, inside a longer word too.

// peopleHere are the IDs of the people of this server an app may know: those
// with an account, and those gone whom it still has.
type peopleHere struct {
	ids     map[string]bool
	lengths map[int]bool
}

func (service *Service) peopleHere(ctx context.Context, appID string) (peopleHere, error) {
	here := peopleHere{map[string]bool{}, map[int]bool{}}
	knows := func(userID string) {
		if userID != "" {
			here.ids[userID], here.lengths[len(userID)] = true, true
		}
	}
	for after := ""; ; {
		found, err := service.checks.Accounts(ctx, account.AccountsWanted{After: after, Most: account.MostAccounts})
		if err != nil {
			return here, err
		}
		for _, each := range found {
			knows(each.UserID)
		}
		if len(found) < account.MostAccounts {
			break
		}
		after = found[len(found)-1].After()
	}
	gone, err := readNames(ctx, service.records(), `SELECT user_id FROM app_gone_people WHERE app_id = ?`, appID)
	for _, each := range gone {
		knows(each)
	}
	return here, err
}

// in are those a text names, each once, in the order they come.
func (here peopleHere) in(text string) (people []string) {
	seen := map[string]bool{}
	for at := range len(text) {
		for length := range here.lengths {
			if end := at + length; end <= len(text) && here.ids[text[at:end]] && !seen[text[at:end]] {
				people = append(people, text[at:end])
				seen[text[at:end]] = true
			}
		}
	}
	return people
}

// without is a text with none of them in it, and whether there was one. What
// stood before one and after it may be another together: it goes as it is made.
func (here peopleHere) without(text string) (string, bool) {
	kept := make([]byte, 0, len(text))
	for at := range len(text) {
		kept = append(kept, text[at])
		for length := range here.lengths {
			if from := len(kept) - length; from >= 0 && here.ids[string(kept[from:])] {
				kept = kept[:from]
				break
			}
		}
	}
	return string(kept), len(kept) < len(text)
}

// outOf is a JSON value with none of them in it: nor in a text that is JSON of
// its own, which the app reads as it does the rest. One such with none of them
// stays as it is written.
func (here peopleHere) outOf(raw []byte) (json.RawMessage, error) {
	value, err := readJSONValue(raw)
	if err != nil {
		return nil, err
	}
	value, _ = here.cleaned(value)
	return inOneWord(value)
}

// cleaned is a value read from JSON with none of them in it, and whether there was one.
func (here peopleHere) cleaned(value any) (any, bool) {
	switch value := value.(type) {
	case string:
		// What it holds first: a letter of an ID may be written as its number there.
		if readsAsJSON(value) {
			if within, err := readJSONValue([]byte(value)); err == nil {
				if within, had := here.cleaned(within); had {
					if written, err := inOneWord(within); err == nil {
						return string(written), true
					}
				}
			}
		}
		return here.without(value)
	case json.Number:
		if _, had := here.without(string(value)); had {
			return "", true
		}
	case []any:
		named := false
		for index, each := range value {
			clean, had := here.cleaned(each)
			value[index], named = clean, named || had
		}
		return value, named
	case map[string]any:
		kept, named := make(map[string]any, len(value)), false
		for _, key := range slices.Sorted(maps.Keys(value)) {
			clean, had := here.cleaned(value[key])
			name, inKey := here.without(key)
			kept[name], named = clean, named || had || inKey
		}
		return kept, named
	}
	return value, false
}

// readsAsJSON says whether a text is JSON of its own.
func readsAsJSON(text string) bool {
	inside := strings.TrimSpace(text)
	return inside != "" && strings.Contains(`{["`, inside[:1]) && json.Valid([]byte(inside))
}

// withPeopleAs is a text with each of the people's IDs in it as what they go as.
func withPeopleAs(text string, people []string, as func(userID string) string) string {
	pairs := make([]string, 0, 2*len(people))
	for _, each := range people {
		pairs = append(pairs, each, as(each))
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

// inOneOrder is a JSON value written the one way: the same for the same value,
// and with no letter of a word written as its number.
func inOneOrder(raw []byte) ([]byte, error) {
	value, err := readJSONValue(raw)
	if err != nil {
		return nil, err
	}
	return inOneWord(value)
}

func readJSONValue(raw []byte) (value any, err error) {
	reader := json.NewDecoder(bytes.NewReader(raw))
	reader.UseNumber()
	err = reader.Decode(&value)
	return value, err
}

func inOneWord(value any) ([]byte, error) {
	out := bytes.Buffer{}
	writer := json.NewEncoder(&out)
	writer.SetEscapeHTML(false)
	err := writer.Encode(value)
	return bytes.TrimSpace(out.Bytes()), err
}
