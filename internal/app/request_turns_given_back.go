package app

import "net/http"

// giveTurnsBack gives a request's turns (request_admission.go) back for
// good, once the rest of its work is others': an app's function running — its
// calls of the API are requests through the server's own router, each taking
// the server's turns as one come alone — or waiting for one of the app's
// workers; the pages and databases an app makes for the people opening it;
// the operation an agent left a person to finish; an outside server's answer,
// as an app's relay, a link's site, an external service, a mail server, a
// sign-in provider, an app list or another service's API gives it. Held
// meanwhile, as many people pressing one app's button at once as the server
// lets write at a time each waited for a turn another of them held: twelve at
// once on ten processors all took ten seconds, five of them refused, and no
// other write of the server's went in that time. Twelve people's requests to an
// outside server that doesn't answer did the same to everyone else's for as
// long as it was waited for, ten seconds to a minute, or minutes for a package.
//
// They are not taken again for the answer, as whileWaiting takes them: what
// is left is to say what was done, and told the server is busy then, its
// sender would do it twice. So it is for a route that does little after it:
// the one thing it asked for kept, in a few short writes, which wait for the
// one write connection as any do. One that goes on to a whole change takes
// its turn again for it (buttonSlackStepRefusals). What the server keeps in
// storage of its own elsewhere — files, backups — isn't such a wait: reading
// it is part of a request's work.
//
// It is no edit under way from then on either (write_lane.go): work in the
// background doesn't step aside for a wait.
func giveTurnsBack(request *http.Request) {
	leaveWriteLane(request.Context())
	if turns, _ := request.Context().Value(requestTurnsKey{}).(*requestTurns); turns != nil {
		turns.give()
	}
}
