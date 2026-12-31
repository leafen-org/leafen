package app

import (
	"errors"
	"net/http"
	"strconv"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A write refused for the disk (data_disk_floor.go) says which of two it
// is, and to whom (2026-11-27: a hosting platform's 0.5 GB trial volume,
// smaller than the floor then was, read "almost full, ask the server's
// administrator to free space" to the administrator who had just set the
// server up): the disk too full, which freeing space mends, or too small
// for the write, which only a larger disk mends. An administrator of the
// server is told what to do — on Railway, which the server knows it runs on
// (setup_hosting_platform.go), to grow its volume there; anyone else is told
// whom to ask. The refusal's cause goes beside its code
// (api_error_because.go) for the screens to say in the person's language,
// and its message says the same in English for an agent or another client.
// The disk the stored files are on may also not be there at all
// (stored_files_disk.go), which connecting it again mends.

var serverDiskRefusalMessages = map[string]string{
	serverDiskRefusalFull: "The server's disk is almost full. Ask the server's administrator to free space; " +
		"this works again once there is room.",
	serverDiskRefusalSmall: "The server's disk is too small to hold this. Ask the server's administrator for a larger disk.",
	serverDiskRefusalFullAdministrator: "The server's disk is almost full. Free space on it, or move the data folder " +
		"to a larger disk; this works again once there is room.",
	serverDiskRefusalSmallAdministrator: "The server's disk is too small to hold this. Move the data folder to a larger disk.",
	serverDiskRefusalFullRailway: "The server's Railway volume is almost full. Grow it in Railway: open the volume " +
		"and choose Live Resize (on the Hobby and Pro plans; a Trial or Free plan's volume stays at 0.5 GB). " +
		"This works again once there is room.",
	serverDiskRefusalAway: "The disk this server keeps files on isn't connected. Ask the server's administrator to connect it; " +
		"this works again once it is back.",
	serverDiskRefusalAwayAdministrator: "The disk this server keeps files on (storage in its data folder) isn't connected. Connect it again; " +
		"this works again once it is back.",
	serverDiskRefusalSmallRailway: "The server's Railway volume is too small to hold this. Grow it in Railway: open " +
		"the volume and choose Live Resize (on the Hobby and Pro plans; a Trial or Free plan's volume stays at 0.5 GB).",
}

// serverDiskRefusalCause is how a write refused for the disk (refusal, from
// requireDataDiskRoom) is said to whoever asked, as one of the
// serverDiskRefusal causes.
func serverDiskRefusalCause(event *core.RequestEvent, refusal error) string {
	small := errors.Is(refusal, errServerDiskSmall)
	railway := setupHostingPlatform() == setupPlatformRailway
	switch administers := serverDiskAskerAdministers(event); {
	case errors.Is(refusal, errServerDiskAway) && administers:
		return serverDiskRefusalAwayAdministrator
	case errors.Is(refusal, errServerDiskAway):
		return serverDiskRefusalAway
	case !administers && small:
		return serverDiskRefusalSmall
	case !administers:
		return serverDiskRefusalFull
	case railway && small:
		return serverDiskRefusalSmallRailway
	case railway:
		return serverDiskRefusalFullRailway
	case small:
		return serverDiskRefusalSmallAdministrator
	}
	return serverDiskRefusalFullAdministrator
}

// serverDiskRefusalMessage is the refusal's message to whoever asked.
func serverDiskRefusalMessage(event *core.RequestEvent, refusal error) string {
	return serverDiskRefusalMessages[serverDiskRefusalCause(event, refusal)]
}

// serverDiskAskerAdministers says whether the request's account administers
// the server.
func serverDiskAskerAdministers(event *core.RequestEvent) bool {
	if event == nil || event.Auth == nil {
		return false
	}
	administrator, err := isAdministrator(event.App, event.Auth.Id)
	// dropped read: words only; unread, the refusal is worded for someone who doesn't administer the server
	return err == nil && administrator
}

// serverDiskRetryAfter says when to look again: a full disk may have room in
// a while; a disk too small for the write has none until it is replaced.
func serverDiskRetryAfter(event *core.RequestEvent, refusal error) {
	if !errors.Is(refusal, errServerDiskSmall) {
		event.Response.Header().Set("Retry-After", strconv.Itoa(dataDiskRetryAfter))
	}
}

// fullDiskAnswer is the answer of a request that failed because the disk had no
// room for what it writes, whatever its route says of a failure: that, and what
// to do about it, in the words of a write refused before it began. Told as any
// failure, it read "try again later", which nothing but room mends. The health
// check keeps its own answer, which programs read.
func fullDiskAnswer(event *core.RequestEvent, status int, code, message string, cause error) (int, string, string) {
	if status < http.StatusInternalServerError || code == errorCodeServerDiskLow || !diskFull(cause) || isHealthCheck(event.Request) {
		return status, code, message
	}
	said := serverDiskRefusalCause(event, errServerDiskLow)
	apiErrorBecause(event, "", said)
	return http.StatusInsufficientStorage, errorCodeServerDiskLow, serverDiskRefusalMessages[said]
}

// writeServerDiskLow answers a write refused for the disk: 507, the reason
// in the asker's words, and when to look again.
func writeServerDiskLow(event *core.RequestEvent, operation string, refusal error) error {
	serverDiskRetryAfter(event, refusal)
	cause := serverDiskRefusalCause(event, refusal)
	apiErrorBecause(event, "", cause)
	return apiErrorWithCause(event, http.StatusInsufficientStorage, errorCodeServerDiskLow,
		serverDiskRefusalMessages[cause], operation, "disk-floor", errorCodeServerDiskLow, refusal)
}
