package v3

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"unicode"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/delivery"
)

// What a person is asked before an app of theirs does what AppRule says is
// asked about, or their agent what AgentAsks says is: what it does, to what, and whom it opens something to, as the
// drive's screens say it. A change of who has access is made and undone, so
// the question names whom it reaches as the change itself would; what the
// drive would refuse is asked nothing about, for its handler to refuse.

// AppQuestion words the question for a request an app or an agent makes as a person, in
// a language of theirs, or is account.ErrAppUnasked where there is nothing
// to ask. It changes nothing.
func (api *API) AppQuestion(request *http.Request, language string) (account.AppQuestion, error) {
	identity, ok := account.FromRequest(request)
	if !ok {
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	person, err := api.join(request.Context(), identity)
	if err != nil {
		return account.AppQuestion{}, err
	}
	asking := &asking{api: api, person: person, words: askWords[delivery.WrittenLanguage(language)]}
	if asking.words == nil {
		asking.words = askWords[delivery.English]
	}
	askRoutes.ServeHTTP(asking, request)
	if refused := new(apiError); errors.As(asking.err, &refused) || errors.Is(asking.err, errNotFound) || errors.Is(asking.err, errInsufficient) {
		// The handler refuses it in its own words.
		return account.AppQuestion{}, account.ErrAppUnasked
	}
	if !asking.question.Always {
		// What is asked each time is never a kind said yes to for an hour.
		asking.question.Kind = agentRuleOf(request).kind
	}
	return asking.question, asking.err
}

// asking is a question on its way. It takes the place of a response, which
// the router hands each route's function; none is written.
type asking struct {
	api      *API
	person   member
	words    map[string]string
	question account.AppQuestion
	err      error
}

func (*asking) Header() http.Header             { return http.Header{} }
func (*asking) Write(bytes []byte) (int, error) { return len(bytes), nil }
func (*asking) WriteHeader(int)                 {}

// askRoutes are the routes asked about that have words of their own.
var askRoutes = func() *http.ServeMux {
	routes := http.NewServeMux()
	asks := map[string]func(*asking, *http.Request) error{
		"PATCH " + Root + "files/{fileId}":                                      (*asking).opens,
		"DELETE " + Root + "files/{fileId}":                                     (*asking).deletes,
		"DELETE " + Root + "files/trash":                                        (*asking).emptiesTrash,
		"DELETE " + Root + "files/{fileId}/revisions/{revisionId}":              (*asking).deletesVersion,
		"PATCH " + Root + "files/{fileId}/revisions/{revisionId}":               (*asking).publishes,
		"POST " + Root + "files/{fileId}/permissions":                           (*asking).shares,
		"PATCH " + Root + "files/{fileId}/permissions/{permissionId}":           (*asking).changesShare,
		"DELETE " + Root + "files/{fileId}/permissions/{permissionId}":          (*asking).endsShare,
		"POST " + Root + "files/{fileId}/permissions/{permissionId}/invitation": onFile("invites"),
		"POST " + Root + "files/{fileId}/accessproposals":                       plainly("asksAccess"),
		"POST " + Root + "files/{fileId}/accessproposals/{proposalId}":          (*asking).answersAccess,
		"POST " + Root + "files/{fileId}/approvals/{approval}":                  (*asking).answersApproval,
		"POST " + Root + "files/{fileId}/letters":                               (*asking).writes,
		"POST " + Root + "files/{fileId}/signature:request":                     (*asking).asksToSign,
		"POST " + Root + "files/{fileId}/signature:cancel":                      onFile("cancelsSignature"),
		"PATCH " + Root + "drives/{driveId}":                                    (*asking).changesDrive,
		"DELETE " + Root + "drives/{driveId}":                                   (*asking).deletesDrive,
		"PATCH " + teamDrivesRoot + "/{driveId}":                                (*asking).changesDrive,
		"DELETE " + teamDrivesRoot + "/{driveId}":                               (*asking).deletesDrive,
		"POST " + Root + "templates":                                            plainly("givesTemplate"),
		"PATCH " + Root + "templates/{fileId}":                                  onFile("changesTemplate"),
		"DELETE " + Root + "templates/{fileId}":                                 onFile("endsTemplate"),
		"POST " + Root + "versions/restore":                                     (*asking).rewinds,
		TakeoutPath:                                                             plainly("takesOut"),
		"PATCH " + UploadRoot + "files/{fileId}":                                (*asking).movesByUpload,
		"PATCH " + UploadAlias + "files/{fileId}":                               (*asking).movesByUpload,
	}
	for pattern, ask := range organizationAsks {
		asks[pattern] = ask.of
	}
	for pattern, ask := range asks {
		routes.HandleFunc(pattern, func(response http.ResponseWriter, request *http.Request) {
			asking := response.(*asking)
			asking.err = ask(asking, request)
		})
	}
	return routes
}()

// title is what a question says first: what is done, and the item's name.
func (asking *asking) title(word, name string) {
	asking.question.Does = asking.words[word]
	if name != "" {
		asking.question.Does += " · ‘" + oneLine(name) + "’"
	}
}

// more adds a line to a question: one of the words, with what it is said of.
func (asking *asking) more(word string, of ...string) {
	pairs := make([]string, 0, 2*len(of))
	for at, value := range of {
		pairs = append(pairs, "{"+string(rune('1'+at))+"}", oneLine(value))
	}
	asking.question.Details = append(asking.question.Details, strings.NewReplacer(pairs...).Replace(asking.words[word]))
}

// oneLine is a name, which is someone else's to choose, as a question says
// it: on one line and no longer than a name is.
func oneLine(name string) string {
	name = strings.Join(strings.FieldsFunc(name, func(one rune) bool {
		return unicode.IsSpace(one) || unicode.IsControl(one) || unicode.In(one, unicode.Cf)
	}), " ")
	if runes := []rune(name); len(runes) > 120 {
		name = string(runes[:120]) + "…"
	}
	return name
}

// file is the item a request is about, as the person sees it.
func (asking *asking) file(request *http.Request) (*file, string, error) {
	return asking.api.find(request.Context(), asking.api.store.DB(), asking.person, request.PathValue("fileId"), "reader")
}

// tried runs a change and undoes it.
func (asking *asking) tried(ctx context.Context, change func(q querier) error) error {
	tx, err := asking.api.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	return change(tx)
}

// body reads what a request sends, as its handler will.
func body[T any](request *http.Request) (T, error) {
	var sent T
	if request.Body == nil {
		return sent, nil
	}
	if err := readJSON(request.Body, &sent); err != nil {
		return sent, invalid("Invalid JSON payload received.")
	}
	return sent, nil
}

// who is whom a permission is for, as a question names them, with a word on
// one outside the organization.
func (asking *asking) who(ctx context.Context, perm permission) (string, bool, error) {
	named := []permission{perm}
	if err := asking.api.nameThem(ctx, named); err != nil {
		return "", false, err
	}
	perm = named[0]
	switch perm.kind {
	case "anyone":
		return asking.words["anyone"], false, nil
	case "domain":
		return asking.words["organization"], false, nil
	case "group":
		return asking.words["group"] + " " + perm.name, false, nil
	}
	name := perm.name
	switch {
	case name == "":
		name = perm.email
	case perm.email != "":
		name += " (" + perm.email + ")"
	}
	outside, err := asking.api.isOutside(ctx, perm.userID)
	return name, outside || perm.userID == "", err
}

func (asking *asking) role(role string) string {
	if word := asking.words["role."+role]; word != "" {
		return word
	}
	return role
}

// onFile asks of something done with an item that a word says whole.
func onFile(word string) func(*asking, *http.Request) error {
	return func(asking *asking, request *http.Request) error {
		item, _, err := asking.file(request)
		if err == nil {
			asking.title(word, item.Name)
		}
		return err
	}
}

// plainly asks of something a word says whole.
func plainly(word string) func(*asking, *http.Request) error {
	return func(asking *asking, _ *http.Request) error {
		asking.title(word, "")
		if asking.words[word+"More"] != "" {
			asking.more(word + "More")
		}
		return nil
	}
}
