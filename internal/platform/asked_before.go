package platform

import (
	"context"
	"slices"
)

// What a package asks, as a window made before the list read it: a desktop
// app draws the screens it carries, so an administrator with the app of
// 0.10.2 reviews an install on a newer server by these fields, each of which
// it leaves out unsaid where the answer hasn't it. They say what the list's
// lines do (askedBy), of the same package; a window that knows the list reads
// that alone. A kind newer than those fields goes among the addresses it
// reaches, which that window draws a line each: as the sentence the list says
// it by, so that nothing it asks is missing there. A field here goes only once
// no app that reads it can reach a server.

// reachBefore is an outside address in those fields: where, the secrets it
// carries, and whether it is on the private network.
type reachBefore struct {
	URL            string   `json:"url"`
	PrivateNetwork bool     `json:"privateNetwork,omitempty"`
	Secrets        []string `json:"secrets,omitempty"`
}

func reachesBefore(relays []askedItem, language string) []reachBefore {
	reaches := []reachBefore{}
	for _, each := range relays {
		name := each.Name
		if each.Setting != "" {
			name = settingWords.with(language, quoted(language, each.Setting))
		}
		reaches = append(reaches, reachBefore{URL: name, PrivateNetwork: each.Private, Secrets: each.Secrets})
	}
	return reaches
}

// untoldBefore are the kinds that window has no field for, fieldBefore those
// it has, and leftBefore those it goes without: what an app has within itself
// or adds where its person is, which that window never told, and the lines
// that say there is none. A kind is in one of them (scripts/generate-app-asks.mjs).
var (
	untoldBefore = []string{askedWeb, askedWebHTTP, askedHooks, askedMail, askedAddresses, askedOutsidePages, askedCarriedLogins, askedAccounts, askedCarries, askedThrough, askedUnits,
		askedPeopleByEmail, askedEmails,
		askedFiles, askedPlugins, askedGuestActions, askedGuestFiles, askedGuestMail, askedGuestReaches, askedImagesAnywhere, askedFrames, askedJobs, askedKept, askedCalled, askedFollows}
	fieldBefore = []string{askedUses, askedLinks, askedTables, askedEvents, askedWebRTC, askedPrivateNetwork, askedRelay, askedSockets, askedDirect, askedLogins, askedCredentials,
		askedWebhooks, askedEndpoints, askedGuests, askedPublicEndpoints, askedDevice, askedAgentDoes, askedAgentAsks, askedAgentReads, askedNotices, askedSchedules}
	leftBefore = []string{askedDetails, askedNoData, askedNoOutside, askedStandsOpen, askedNoGuests, askedDriveFiles, askedDriveMakes, askedSharedDrives, askedOpens, askedBlocks, askedSidePanel,
		askedSlashItems, askedMenuActions, askedPropertyEditors, askedLongRunning, askedRoomLoop, askedRooms, askedMemory, askedTimeout, askedStorage}
)

// toldBefore are the sentences of untoldBefore's kinds, as addresses of that window's,
// and of any other the install leaves off: that window's own words would have
// it open.
func toldBefore(lines []askedLine) []reachBefore {
	told := []reachBefore{}
	for _, line := range lines {
		if slices.Contains(untoldBefore, line.Kind) || slices.ContainsFunc(line.Items, func(item askedItem) bool { return item.Stands != "" }) {
			for _, said := range line.plain {
				told = append(told, reachBefore{URL: said})
			}
		}
	}
	return told
}

// askedBefore are those fields, by a package's lines.
func askedBefore(lines []askedLine, manifest Manifest, language string) map[string]any {
	of := func(kind string) []askedItem {
		if at := slices.IndexFunc(lines, func(line askedLine) bool { return line.Kind == kind }); at >= 0 {
			return lines[at].Items
		}
		return nil
	}
	names := func(kind string) []string {
		named := []string{}
		for _, each := range of(kind) {
			named = append(named, each.Name)
		}
		return named
	}
	fields := map[string]any{"notices": manifest.Notices, "agent": manifest.agentMay(language), "schedules": names(askedSchedules),
		"network": append(reachesBefore(of(askedRelay), language), toldBefore(lines)...), "sockets": manifest.socketReach(language), "credentials": names(askedCredentials),
		"logins": manifest.loginNames(), "direct": manifest.directReach(), "webhooks": names(askedWebhooks),
		"endpoints": names(askedEndpoints), "publicEndpoints": names(askedPublicEndpoints), "device": names(askedDevice),
		"webrtc": manifest.keepsWebRTC(), "tables": names(askedTables), "events": names(askedEvents)}
	if manifest.Guests != nil {
		fields["guests"] = manifest.Guests.MaxPerRoom
	}
	return fields
}

// installedBefore are what is open to the app installed, by which such a
// window marks what an update asks anew.
func (service *Service) installedBefore(ctx context.Context, manifest Manifest, language string) map[string]any {
	was, told := service.askedOf(ctx, manifest, language, func(string) []byte { return nil }), []askedLine{}
	for _, row := range askedRows {
		if items := row.asks(was); len(items) > 0 {
			told = append(told, askedLine{Kind: row.kind, plain: row.says(was, items)})
		}
	}
	return map[string]any{"uses": service.usesOf(ctx, manifest, language), "network": append(reachesBefore(was.relays(), language), toldBefore(told)...)}
}
