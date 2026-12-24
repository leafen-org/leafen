package app

import (
	"context"
	"time"
)

// paced says whether a client's requests go at its connection's pace — its
// budget's (notion_provider_budget.go) and Notion's Retry-After, shared by
// everyone reading the connection. Notion's do; a bundle another tool made,
// staged in a workspace of its own, is read through Leafen's own router in this
// process (notionBundleTransport), where that pace only made the scan and the
// run wait between requests (2026-11-24: an Obsidian vault of 2,401 pages
// scanned at about 0.9 pages a second, some 45 minutes, while the server's
// CPU sat at 0.7%). Such a client keeps its connection's other shared state
// (one top-level read at a time, notion_import_scope_walk.go); the scan reads
// one step after another (notion_migration_scan_on.go), and what asks several
// at once asks at most notionProviderMaximumConcurrentRequests.
func (client notionProviderClient) paced() bool {
	if client.admission == nil || client.connectionID == "" {
		return false
	}
	_, inProcess := client.client.Transport.(notionBundleTransport)
	return !inProcess
}

// How long Notion is asked for an answer someone waits for: a connection
// being saved or a file being copied again; and for what an answer can do
// without, a connection's name, whether it reaches a migration or whether it
// reads comments.
const (
	notionProviderAwaitedMost  = 30 * time.Second
	notionProviderAwaitedAside = 5 * time.Second
)

// notionProviderAnswerTime is what Notion's answer needs of the caller's time
// once the wait it asked for is over.
const notionProviderAnswerTime = 2 * time.Second

// awaited is the client for a read someone waits for, a person at a screen or
// an agent's call, and the read's time, at most `most` of the caller's: a
// wait Notion asks for that leaves time for an answer is waited out in it,
// and a longer one is answered at once with how long it is (waitsOut).
// Without the two together a press stands as long as Notion asks, hours at
// times. What a job reads doesn't go through it: the job gives its worker
// back and goes on when the wait is over (scheduleNotionProviderRateLimit).
func (client notionProviderClient) awaited(ctx context.Context, most time.Duration) (notionProviderClient, context.Context, context.CancelFunc) {
	ctx, cancel := context.WithTimeout(ctx, most)
	client.waitOutRateLimit = true
	return client, ctx, cancel
}

// now is the time as the connection's pace keeps it.
func (client notionProviderClient) now() time.Time {
	if client.admission == nil {
		return time.Now()
	}
	return client.admission.clock.now()
}

// outlasted says whether a wait Notion asks for, until retryAt, goes past the
// time of a read someone waits for, its answer included.
func (client notionProviderClient) outlasted(ctx context.Context, retryAt time.Time) bool {
	deadline, ok := ctx.Deadline()
	wait := retryAt.Sub(client.now())
	return client.waitOutRateLimit && ok && wait > 0 && wait+notionProviderAnswerTime > time.Until(deadline)
}

// waitsOut waits until Notion lets a read someone waits for ask again, and
// says whether it may. A wait it can't outlast isn't begun: the caller hears
// at once how long Notion asks for, instead of at the end of its time. At the
// connection's pace the lane holds the next try until then; a client without
// one — a token just handed over, which no connection keeps yet — waits here,
// a second at least, so a wait of none doesn't ask without a pause.
func (client notionProviderClient) waitsOut(ctx context.Context, retryAt time.Time) bool {
	if client.paced() {
		return client.waitOutRateLimit && !client.outlasted(ctx, retryAt)
	}
	retryAt = client.now().Add(max(retryAt.Sub(client.now()), notionProviderRetryWaits[0]))
	if !client.waitOutRateLimit || client.outlasted(ctx, retryAt) {
		return false
	}
	timer := time.NewTimer(retryAt.Sub(client.now()))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
