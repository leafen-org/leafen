package v3

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"leafen.org/leafen/internal/account"
)

// Whoever has the link of an item open to anyone with it reads it with no
// sign-in, as the original lets them: the item, what is in it when it is a
// folder, their content, and a file's comments. This is the one place it is said who that is
// and which of the API's routes answer them (openRoutes); every other route
// refuses a request with no sign-in, as it always has (person).
//
// They are asked their role as anyone is (role), and are no one's: no
// person's permission reaches them, no group's and no organization's, they
// are outside every organization, and they read and no more, whatever role
// the link gives to those who sign in. What an answer tells them is picked
// field by field (anonymous_read.go), so that one added to an item's
// resource later isn't told them by itself. The drive keeps nothing of
// them — no state, no place in a list, no view counted beside people's — but
// that the file was opened or downloaded, which its log tells administrators.
//
// What one request of theirs does is bounded, whatever a folder the link
// opens holds, as they may be anyone and ask as often as the server lets an
// address: a route of theirs reads a bounded number of items, and where what
// they asked for goes on past that, it says so and goes on from there when
// asked again (a list, openReadMost), or refuses, saying why (an archive,
// anonymousArchiveMost). A route added to openRoutes keeps to this.

// AnonymousID stands where a person's ID does for whoever asks with no
// sign-in: no account has it, whose IDs are letters and digits. It isn't "",
// which is no one at all, such as the owner of a shared drive's item, and
// which the organization's rules take for none of its guests.
const AnonymousID = "~anonymous"

// What those with no sign-in, who may be anyone and any number, may have the
// server keep.
const (
	// anonymousAgain is how long their reading a file, or downloading it, is
	// one event of the log, from the first of them on, whoever each is.
	anonymousAgain = time.Hour
	// anonymousPicked is how many items one archive of theirs is asked for,
	// and anonymousArchives how many such archives wait to be downloaded at
	// once: past it the oldest goes, and no person's does for it.
	anonymousPicked   = 200
	anonymousArchives = 500
	// anonymousArchiveMost is how many items one archive of theirs holds at
	// most, those picked and all in them counted, what they may not see too,
	// and anonymousWalks how many the server goes through at once, the next
	// waiting its turn.
	anonymousArchiveMost = 10_000
	anonymousWalks       = 2
	// openReadMost is how many of a folder's items one list of theirs reads
	// at most, those it passes over among them: as many as a page of anyone's
	// list may hold (pageSizeOf).
	openReadMost = 1000
)

// anonymous says whether a request came with no sign-in.
func (person member) anonymous() bool { return person.UserID == AnonymousID }

func anonymousMember() member {
	return member{Identity: account.Identity{UserID: AnonymousID}, groups: &inGroups{}, domains: &inDomains{}, blocks: &blocks{}, published: &published{}}
}

// hiddenFrom says whether an item isn't there for a person, whatever its
// permissions and its folders' give: with no sign-in, one in the trash, and
// a shortcut to what isn't open itself, for it bears the name of what is
// closed.
func (api *API) hiddenFrom(ctx context.Context, person member, item *file) (bool, error) {
	if !person.anonymous() {
		return false, nil
	}
	if item.Trashed {
		return true, nil
	}
	if !item.isShortcut() {
		return false, nil
	}
	_, _, state, err := api.pointedTo(ctx, person, item)
	return state != "", err
}

// anonymousRole is the role of whoever asks with no sign-in: a reader's on
// what is open to anyone with the link.
func (api *API) anonymousRole(ctx context.Context, q querier, person member, item *file) (string, error) {
	if hidden, err := api.hiddenFrom(ctx, person, item); err != nil || hidden {
		return "", err
	}
	role, err := api.roleHeld(ctx, q, person, item)
	if err != nil || role == "" {
		return "", err
	}
	return "reader", nil
}

// publishedBy says whether what someone owns may be open to anyone with the
// link now, and publishedIn whether what a shared drive has may: the
// organization's settings and trust rules are asked each time it is read, so
// that a link made before they closed closes with them.
func (api *API) publishedBy(ctx context.Context, owner string) (bool, error) {
	values, err := api.directory.SettingFor(ctx, owner, externalSharing)
	if err != nil {
		return false, err
	}
	return api.publishesOf(ctx, func() (trusted, error) { return api.side(ctx, owner, "") }, values)
}

func (api *API) publishedIn(ctx context.Context, q querier, driveID, unit string) (bool, error) {
	values, err := api.directory.Setting(ctx, unit, externalSharing)
	if err != nil {
		return false, err
	}
	return api.publishesOf(ctx, func() (trusted, error) { return api.trustDrive(ctx, q, driveID) }, values)
}

// published is what publishedOnce read for a request.
type published struct {
	mutex sync.Mutex
	open  map[string]bool
}

// publishedOnce is whether what one owner, or one shared drive, has may be
// open to anyone with the link, read once of each for a request: a folder's
// items are mostly one's.
func (person member) publishedOnce(of string, read func() (bool, error)) (bool, error) {
	if person.published == nil {
		return read()
	}
	person.published.mutex.Lock()
	defer person.published.mutex.Unlock()
	if open, known := person.published.open[of]; known {
		return open, nil
	}
	open, err := read()
	if err == nil {
		if person.published.open == nil {
			person.published.open = map[string]bool{}
		}
		person.published.open[of] = open
	}
	return open, err
}

// openRoutes are the routes that answer with no sign-in too, each with the
// method for a person and the one for anyone with the link.
func (api *API) openRoutes() {
	open := func(pattern string, person, anyone func(http.ResponseWriter, *http.Request, member)) {
		api.mux.HandleFunc(pattern, api.orAnyone(person, anyone))
	}
	open(filesGetHTTPMethod+" "+filesGetPath, api.getFile, api.readFile)
	open(filesListHTTPMethod+" "+filesListPath, api.listFiles, api.readFolder)
	open(filesContentLinkHTTPMethod+" "+filesContentLinkPath, api.contentLink, api.contentLink)
	open(filesArchiveHTTPMethod+" "+filesArchivePath, api.prepareArchive, api.prepareArchive)
	open(captionsListHTTPMethod+" "+captionsListPath, api.listCaptions, api.readCaptions)
	open(captionsGetHTTPMethod+" "+captionsGetPath, api.getCaption, api.readCaption)
	// A file's comments, as anyone who may view it reads them (anonymous_comments.go).
	open(commentsListHTTPMethod+" "+commentsListPath, api.listComments, api.readComments)
	// A presentation's audience asks where its session takes anyone's questions (audience.go).
	open(audienceGetHTTPMethod+" "+audienceGetPath, api.askedAudience, api.askedAudience)
	open(audienceAskHTTPMethod+" "+audienceAskPath, api.askAudience, api.askAudience)
	open(audienceVoteHTTPMethod+" "+audienceVotePath, api.voteAudience, api.voteAudience)
	// A file reported to the server's administrators, from its link too (report_admins.go).
	open(reportsSendHTTPMethod+" "+reportsSendPath, api.reportToAdmins, api.reportToAdmins)
	// A file published to the web, read by whoever has its address, as what it was published to lets (publish.go).
	api.mux.HandleFunc(publishedGetHTTPMethod+" "+publishedGetPath, api.showPublished)
	api.mux.HandleFunc(publishedContentHTTPMethod+" "+publishedContentPath, api.publishedContent)
	api.mux.HandleFunc(reportsSendPublishedHTTPMethod+" "+reportsSendPublishedPath, api.reportPublished)
}

// orAnyone runs a person's method for a request with a sign-in, or one that
// means to have one, and the other for a request that carries none.
func (api *API) orAnyone(person, anyone func(http.ResponseWriter, *http.Request, member)) http.HandlerFunc {
	signedIn := api.person(person)
	return func(response http.ResponseWriter, request *http.Request) {
		if !NoSignIn(request) || request.URL.Query().Get("useDomainAdminAccess") == "true" {
			signedIn(response, request)
			return
		}
		defer api.Arrived()()
		request = request.WithContext(context.WithValue(request.Context(), inRequest{}, true))
		asking := anonymousMember()
		if api.checks.PublicOrigin != nil {
			origin, err := api.checks.PublicOrigin(request)
			if err != nil {
				writeError(response, http.StatusBadRequest, "badRequest", "The request names no address.")
				return
			}
			asking.origin = origin
		}
		// What is open now may be closed the next moment, and no one keeps it between.
		response.Header().Set("Cache-Control", "private, no-store")
		api.tendIfDue()
		anyone(response, request, asking)
	}
}

// NoSignIn says whether a request carries no sign-in and doesn't mean to: one
// that came with a credential the server takes for no one's is refused as
// such, not answered as anyone's.
func NoSignIn(request *http.Request) bool {
	_, known := account.FromRequest(request)
	return !known && request.Header.Get("Authorization") == ""
}

// ReadWithNoSignIn says whether a file is open to anyone with the link now,
// and whose it is: its owner's, or of whoever made the shared drive it is in.
// The office's screens draw it with the editors' package that person has
// (package drive's engine.go).
func (api *API) ReadWithNoSignIn(ctx context.Context, fileID string) (whose string, open bool, err error) {
	db := api.store.DB()
	item, _, err := api.find(ctx, db, anonymousMember(), fileID, "reader")
	if errors.Is(err, errNotFound) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if !item.Drive.Valid {
		return item.Owner.String, true, nil
	}
	err = db.QueryRowContext(ctx, `SELECT COALESCE(created_by, '') FROM drives WHERE id = ?`, item.Drive.String).Scan(&whose)
	return whose, err == nil, err
}

// writeUnsigned refuses a request for what only a sign-in opens.
func writeUnsigned(response http.ResponseWriter) {
	writeError(response, http.StatusUnauthorized, "required", "Request is missing required authentication credential.")
}

// addressee is whom a signed address, or a download asked for, was made for,
// answering for itself where they may no longer act: a person of the drive,
// or whoever asked with no sign-in.
func (api *API) addressee(response http.ResponseWriter, request *http.Request, userID string) (member, bool) {
	if userID == AnonymousID {
		return anonymousMember(), true
	}
	ctx := request.Context()
	person := member{Identity: account.Identity{UserID: userID}}
	if api.checks.MayAct != nil {
		if may, err := api.checks.MayAct(ctx, userID); err != nil || !may {
			writeError(response, http.StatusForbidden, "forbidden", "The user does not have access to the drive.")
			return person, false
		}
	}
	if err := api.store.DB().QueryRowContext(ctx, `SELECT organization_id, root_folder_id FROM members WHERE user_id = ?`, userID).Scan(
		&person.organizationID, &person.rootFolderID); err != nil {
		http.NotFound(response, request)
		return person, false
	}
	return person, true
}

// spokenBy is the language a request's browser asks for before others, ""
// where it says none: that of whoever asks with no sign-in.
func spokenBy(request *http.Request) string {
	first, _, _ := strings.Cut(request.Header.Get("Accept-Language"), ",")
	tag, _, _ := strings.Cut(first, ";")
	return strings.TrimSpace(tag)
}
