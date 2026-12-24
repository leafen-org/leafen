package platform

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// The people an app has its person choose among (pickPeople in the screen
// module), as the window Leafen draws over the app's screen lists them
// (platform-web/src/pickPeople.ts): whom that person finds here, who may not
// use the app told apart. The window is Leafen's, so it has the addresses the
// person is shown elsewhere; the app hears of those they chose alone, by ID
// and name.

// pickedMost is how many people the window lists at once: typing narrows them.
const pickedMost = 30

// pickable is a person as the window lists them.
type pickable struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Photo string `json:"photo,omitempty"`
	// You marks the person the window is for, and May who may use the app now.
	You bool `json:"you,omitempty"`
	May bool `json:"may"`
}

// pickPeople answers the window: those the beginning of a word of whose name,
// or of whose address, is find, the person themselves first. more says there
// are others, and alone that they find no one else here.
func (service *Service) pickPeople(response http.ResponseWriter, request *http.Request) {
	app, identity, ok := service.openApp(response, request)
	if !ok {
		return
	}
	if identity.SessionID == "" {
		refuse(response, http.StatusForbidden, "sign_in_needed", "The person chooses people in the app's own page: a key finds them in the services.")
		return
	}
	ctx, text := request.Context(), strings.ToLower(strings.TrimSpace(request.URL.Query().Get("find")))
	found, alone, err := service.pickedAmong(ctx, identity.UserID, text)
	if err != nil {
		refuse(response, http.StatusInternalServerError, "people_unread", "The people of this server couldn't be read.")
		return
	}
	more := len(found) > pickedMost
	found = found[:min(len(found), pickedMost)]
	listed := make([]pickable, 0, len(found))
	for _, each := range found {
		may, err := service.reaches(ctx, app, each.ID)
		if err != nil {
			refuse(response, http.StatusInternalServerError, "people_unread", "The people of this server couldn't be read.")
			return
		}
		listed = append(listed, pickable{ID: each.ID, Name: each.Name, Email: each.Email, Photo: each.Photo, You: each.ID == identity.UserID, May: may})
	}
	answer(response, map[string]any{"people": listed, "more": more, "alone": alone})
}

// pickedAmong are whom a person finds by a text: the person themselves first,
// then whoever's whole name it is, however many it begins, and the rest. There
// are more than are listed where there are others.
func (service *Service) pickedAmong(ctx context.Context, userID, text string) (found []directory.Person, alone bool, err error) {
	sight, err := service.finds(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	own, err := sight.ByID(ctx, userID)
	if err != nil {
		return nil, false, err
	}
	if you, there := own[userID]; there && isFoundBy(you, text) {
		found = append(found, you)
	}
	others, err := sight.Find(ctx, text, pickedMost+2)
	if err == nil && len(others) == pickedMost+2 && utf8.RuneCountInString(text) > 1 {
		others, err = sight.Find(ctx, text, account.MostAccounts)
	}
	if err != nil {
		return nil, false, err
	}
	whole := func(each directory.Person) bool { return strings.EqualFold(each.Name, text) }
	for _, names := range []bool{true, false} {
		for _, each := range others {
			if each.ID != userID && whole(each) == names {
				found = append(found, each)
			}
		}
	}
	return found, !sight.On(), nil
}

// isFoundBy says whether a text finds a person, as the directory's Find does.
func isFoundBy(person directory.Person, text string) bool {
	if strings.Contains(" "+strings.ToLower(person.Name), " "+text) {
		return true
	}
	for _, address := range append([]string{person.Email}, person.Addresses...) {
		if address != "" && strings.HasPrefix(strings.ToLower(address), text) {
			return true
		}
	}
	return false
}

// personNamed is who an agent of a person's means by a name, an address or an
// ID, of those that person finds: nobody, or several, is a refusal that says
// so, the several by what tells them apart.
func (service *Service) personNamed(ctx context.Context, identity account.Identity, meant string) (string, error) {
	meant = strings.TrimSpace(meant)
	sight, err := service.finds(ctx, identity.UserID)
	if err != nil {
		return "", err
	}
	if meant != "" {
		if byID, err := sight.ByID(ctx, meant); err != nil {
			return "", err
		} else if person, there := byID[meant]; there {
			return person.ID, nil
		}
		if strings.Contains(meant, "@") {
			if byAddress, err := sight.ByAddress(ctx, meant); err != nil {
				return "", err
			} else if person, there := byAddress[meant]; there {
				return person.ID, nil
			}
		}
	}
	found, _, err := service.pickedAmong(ctx, identity.UserID, strings.ToLower(meant))
	if err != nil {
		return "", err
	}
	// A whole name is that person's, whoever else it begins.
	whole := []directory.Person{}
	for _, each := range found {
		if strings.EqualFold(each.Name, meant) || each.Email != "" && strings.EqualFold(each.Email, meant) {
			whole = append(whole, each)
		}
	}
	if len(whole) > 0 {
		found = whole
	}
	switch {
	case meant == "" || len(found) == 0:
		return "", unmeant{code: "person_not_found", said: "No one your person finds here goes by " + quotedShort(meant) + ". Ask them whom they mean: a name, an email address or an ID."}
	case len(found) == 1:
		return found[0].ID, nil
	}
	several := []string{}
	for _, each := range found[:min(len(found), 10)] {
		line := quotedShort(each.Name)
		if each.Email != "" {
			line += " <" + each.Email + ">"
		}
		several = append(several, line+" (ID "+each.ID+")")
	}
	return "", unmeant{code: "person_unclear", said: "Several people go by " + quotedShort(meant) + ": " + strings.Join(several, ", ") +
		". Ask your person which they mean, then give the ID."}
}

// unmeant is an agent's value that names nothing here, or several things.
type unmeant struct{ code, said string }

func (no unmeant) Error() string { return no.said }

// quotedShort is what an agent wrote, or a name, as a refusal repeats it.
func quotedShort(text string) string {
	letters := []rune(oneLine(text))
	return `"` + string(letters[:min(len(letters), 100)]) + `"`
}

// unmeantAs is the refusal an agent is told for one, false for another error.
func unmeantAs(err error) (*account.AppRefusal, bool) {
	no := unmeant{}
	if !errors.As(err, &no) {
		return nil, false
	}
	return &account.AppRefusal{Status: http.StatusUnprocessableEntity, Body: refusalBody(no.code, no.said)}, true
}
