package app

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The settings by which the server sends what it holds to a place it is given
// — its backups and its replica, a move to another server, a standby's code, a
// login provider, the address people come by — are asked about like anything
// else that sends outside (outside_goings.go), once an agent read what came
// from outside. It is asked before the place is tried or called, not only
// before it is kept: an address someone else wrote is told what is here by
// being called at all. What a person set before is theirs, and goes on.

var (
	outsideSaysStandby = mcpWords{"예비 서버의 연결 코드를 만듭니다. 이 코드를 가진 사람은 이 서버의 모든 데이터를 받아 볼 수 있습니다",
		"Makes a standby server’s connection code. Whoever has the code can get all of this server’s data"}
	outsideSaysMovesTo = mcpWords{"옮겨 갈 서버: %s", "The server it moves to: %s"}
	outsideSaysFollows = mcpWords{"데이터를 읽어 올 곳: %s", "Where it reads the data from: %s"}
)

// backupPlaceAddress is where backups off this machine go, as it is told and
// told apart: a WebDAV server's folder is its user's. "" for a folder here.
func backupPlaceAddress(place storedScheduledBackup) string {
	switch {
	case place.Target == scheduledBackupTargetWebDAV && place.WebDAVURL != "":
		if place.WebDAVUsername != "" {
			return fmt.Sprintf("%s (%s)", place.WebDAVURL, place.WebDAVUsername)
		}
		return place.WebDAVURL
	case place.Target == scheduledBackupTargetS3 && place.S3Endpoint+place.S3Bucket != "":
		return strings.TrimRight(place.S3Endpoint, "/") + "/" + place.S3Bucket
	}
	return ""
}

// backupsGoTo is the place a change of the backups has them go to from then
// on: another one, though it is only kept for when they are turned on, and the
// one kept as they are.
func backupsGoTo(current, next storedScheduledBackup) []outsideGoing {
	address := backupPlaceAddress(next)
	if address == "" || address == backupPlaceAddress(current) && (current.Enabled || !next.Enabled) {
		return nil
	}
	return []outsideGoing{goesToServer(address)}
}

// moveGoesTo are the addresses a move's code has this server call, which are
// told as the code has them: the code itself is a secret, and says nothing.
func moveGoesTo(code serverMoveCode) []outsideGoing {
	goings := []outsideGoing{}
	for _, address := range []string{code.To, code.Also} {
		if address != "" {
			goings = append(goings, goesToServer(address))
		}
	}
	return goings
}

// heldBeforeMove asks before a move's code is called, and has the question
// about the move itself say which server that is.
func heldBeforeMove(event *core.RequestEvent, code serverMoveCode) (bool, error) {
	if held, err := heldBeforeOutside(event, moveGoesTo(code)...); held {
		return true, err
	}
	sayWhere(event, outsideSaysMovesTo, code.To, code.Also)
	return false, nil
}

// sayWhere has the question a call asks next name the places it is about, in
// the place of a code's.
func sayWhere(event *core.RequestEvent, words mcpWords, addresses ...string) {
	more := askedMore{}
	for _, address := range addresses {
		if address != "" {
			address = saidWhole(address)
			more.lines = append(more.lines, mcpWords{fmt.Sprintf(words[0], address), fmt.Sprintf(words[1], address)})
		}
	}
	more.told = askedTold(addresses...)
	sayMoreAsked(event, more)
}

// goesToStandby is the code by which another server gets all this one holds.
func goesToStandby() outsideGoing {
	return outsideGoing{Kind: outsideKey, Tool: "standby", Places: []string{"standby"}, Says: outsideSaysStandby}
}

// tunnelGoesTo is the address people come to this server by from then on, and
// with a tunnel's token, whose tunnel it is: links, codes and logins go there.
func tunnelGoesTo(current, next serverTunnelSettings, token string) []outsideGoing {
	named := next.Mode == serverTunnelOwnAddress || next.Mode == serverTunnelToken
	if !named || next.Address == "" || token == "" && next.Address == current.Address && next.Mode == current.Mode {
		return nil
	}
	going := goesToServer(next.Address)
	if token != "" {
		digest := sha256.Sum256([]byte(token))
		going.Places = append(going.Places, "tunnel:"+hex.EncodeToString(digest[:8]))
	}
	return []outsideGoing{going}
}

// heldBeforeServerUses is heldBeforeOutside for an address a setting has the
// server call from then on, for the organization's part of the server.
func heldBeforeServerUses(event *core.RequestEvent, address string) (bool, error) {
	return heldBeforeOutside(event, goesToServer(address))
}
