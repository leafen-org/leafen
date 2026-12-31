package app

import (
	"net/http"
	"net/url"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"leafen.org/leafen/internal/tryapps"
)

const upstreamRepositoryURL = "https://github.com/leafen-org/leafen"

func registerRuntimeConfigRoute(event *core.ServeEvent) {
	event.Router.GET(apiRoot+"/runtime-config", readPublicRuntimeConfig)
}

func readPublicRuntimeConfig(event *core.RequestEvent) error {
	providers := []string{}
	emailRecovery := false
	settings, err := loadAdministratorSettings(event.App)
	// Where sign-up is closed the sign-up page says so as soon as it is
	// asked, with whom to ask if the administrator named someone; sign-up
	// the server's mail can't finish names them too (2026-11-07).
	signupClosed := err != nil || settings.SignupPolicy != administratorSignupPolicyPublic
	signupContact := ""
	if err == nil {
		signupContact = settings.SignupContact
	}
	if err == nil {
		if settings.GoogleEnabled && settings.GoogleClientID != "" && settings.GoogleSecretCipher != "" {
			providers = append(providers, authProviderGoogle)
		}
		buttons, _ := oidcLoginButtons(event.App) // dropped read: offers on the login screen only; unread, none shows this time
		for _, button := range buttons {
			providers = append(providers, button.ID)
		}
		emailRecovery = settings.SMTPEnabled && settings.SMTPHost != "" && settings.SenderAddress != ""
	}
	companySignIn, companySSOOnly := false, false
	if CompanySignInOffered != nil {
		companySignIn, companySSOOnly = CompanySignInOffered(event.App)
	}
	event.Response.Header().Set("Cache-Control", "no-store")
	// A standby says whose; it takes the primary's data when it takes over.
	standbyOf := ""
	backups, backupsErr := loadScheduledBackup(event.App)
	if backupsErr == nil && backups.StandbyEnabled {
		standbyOf = firstNonEmpty(backups.StandbyPrimaryOrigin, "standby")
	}
	// A server whose data moved elsewhere says so, and where
	// (replica_runner.go); one that follows the server that took its data, as
	// its standby, is a standby (server_changes_elsewhere.go).
	moved := readReplicaFence(event.App.DataDir())
	movedTo := ""
	if moved != nil && standbyOf != "" {
		moved = nil
	}
	if moved != nil {
		movedTo = moved.MovedTo
	}
	// The server's code names Leafen's entry in an agent's settings with its
	// name (agent_entry_names.go); it is on the sign-in screens already.
	serverCode, _ := loadServerCode(event.App) // dropped read: names only, as above; unread, none
	return event.JSON(http.StatusOK, publicRuntimeConfig{
		AllowAnonymousBootstrap: false,
		OAuthProviders:          providers,
		NotionOAuthConfigured:   false,
		SignupClosed:            signupClosed,
		SignupContact:           signupContact,
		ServerName:              settings.ServerName,
		ServerAlias:             settings.ServerAlias,
		ServerCode:              strings.ToLower(serverCode),
		EmailRecoveryAvailable:  emailRecovery,
		AppHostname:             configuredPublicAppHostname(),
		PublicAddress:           configuredPublicOrigin(),
		// The start settings' address no longer reaching the server (server_address_reaches_here.go).
		PublicAddressUnreached: startAddressUnreached(event.App) != "",
		PublicAddressCheck:     publicAddressCheck(event.App, event.Request), // the chosen one's (server_public_address_check.go)
		TailscaleAddress:       tailscaleAddressServed(event.App),
		EarlierAddresses:       earlierServerAddresses(),
		LinkedAddresses:        linkedServerAddresses(event.App), // others a link may name it by (server_own_origins.go)
		CompanySignIn:          companySignIn,
		CompanySSOOnly:         companySSOOnly,
		TriesApps:              tryapps.Here() != nil, // started to try apps on (try_apps.go), which its windows say
		ServerMoved:            moved != nil,
		MovedTo:                movedTo,
		ServerPaused:           replicationPaused(event.App),
		ServerHandingOver:      serverHandingOver(event.App),
		StandbyOf:              standbyOf,
		PairAddress:            pairAddress(event.App, backups, backupsErr == nil),
		StandbyFollows:         standbyFollows(event.App),
		HostingPlatform:        setupHostingPlatform(), // the platform it runs on, not a computer of the person's (setup_hosting_platform.go)
		AppPlatform:            appPlatformAvailable,
		AppWorkers:             appWorkerMode,
		AppPlatformMissing:     appPlatformMissingReason(),
		UnsplashCoverEnabled:   unsplashCoverConfigured(),
		Map:                    publicRuntimeMap(settings, err == nil),
		PlaceSearchEnabled:     placeSearchAvailable(event.App, settings, err == nil),
		// The administrators' praise card on the start screen, unless this server turned it off (sponsor_credit.go).
		GitHubSupportLine: sponsorCreditShown(settings, err == nil),
		// Where its pages start, which a desktop app signed in to it opens in the browser.
		PagesEntrance: PagesEntrancePath,
		// That it reads every address of the pages under the entrance
		// (pages_address_space.go), which an app signed in to it makes its
		// links in; one that doesn't say reads the root's alone.
		PagesAddressSpace: true,
		// That it makes the pages a change puts in a body before they are there (pages_to_come.go).
		PagesToCome: true,
		// The services beside the documents that answer now (service_routes.go).
		Services: answeringServices(event.Request.Context()),
		// Those its administrators turned off, which the screens offer nowhere (service_switches.go).
		ServicesOff: servicesTurnedOff(),
		// Those whose data didn't open at this start, which their addresses say (service_maintenance.go).
		ServicesInMaintenance: servicesUnderMaintenance(),
		Legal: publicRuntimeLegalLinks{
			SourceURL: upstreamRepositoryURL,
		},
	})
}

// PagesEntrancePath is where the web app's pages start (web/src/lib/pagesEntrance.ts):
// the root is the service chooser, whose "페이지" card leads here. A server
// that doesn't say it is one where the root itself opens the pages.
const PagesEntrancePath = "/pages"

func configuredPublicAppHostname() string {
	raw := strings.TrimSpace(os.Getenv("LEAFEN_PUBLIC_URL"))
	parsed, err := url.Parse(raw)
	if err != nil || raw == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" || parsed.User != nil || (parsed.Path != "" && parsed.Path != "/") ||
		parsed.RawQuery != "" || parsed.Fragment != "" {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

// CompanySignInOffered says whether a company signs in by a verified domain,
// for the sign-in screen's company sign-in, and whether one it leads to
// takes single sign-on only, which puts it first there; the organization
// module sets it, and without it there is none.
var CompanySignInOffered func(app core.App) (offered, ssoOnly bool)
