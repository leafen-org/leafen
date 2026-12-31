package servicemount

import (
	"context"
	"os"

	"leafen.org/leafen/internal/app"
	"leafen.org/leafen/internal/datafiles"
	"leafen.org/leafen/internal/servicelinks"
	"leafen.org/leafen/internal/storedfiles"
	"leafen.org/leafen/leafen-messenger/messenger"
	"leafen.org/leafen/leafen-messenger/messenger/slackapi"
	"leafen.org/leafen/leafen-messenger/messenger/store"
)

// mountMessenger mounts the messenger under /messenger/. Its file,
// messenger.db, is one of the server's data files: opened as the server
// starts, and in every backup, restore, replica and upgrade; its bytes are in
// its area of the large-file folder; and it is asked before an account is
// deleted.
func mountMessenger() {
	service := messenger.New()
	mountedMessenger = service
	// Its secrets are sealed with the server's key from the moment its file opens.
	service.UseSecrets(store.Keys{Seal: app.SealForService, Unseal: app.UnsealForService, Room: app.RoomForService})
	// The code of the apps whose functions run on the server runs shut in, in a build with apps.
	useHosting(service)
	// Requests for access to the other services' things are told in it too.
	servicelinks.Server().HearRequests(messenger.Name, service.HearRequest)
	servicelinks.Server().HearAnswers(messenger.Name, service.HearAnswer)
	datafiles.Register(service.DataFile())
	service.UseStoredFiles(storedfiles.Register(messenger.Name, service.HoldsStored))
	storedfiles.Releases(messenger.Name, service.Released())
	// Whom an inviter adds from the server is whom the server's directory
	// lets them find: the one rule the drive's share dialog keeps too. The
	// directory is made as the drive is mounted, after this.
	service.UseServerPeople(func(ctx context.Context, viewer, text string, most int) ([]messenger.ServerPerson, error) {
		sight, err := familyDirectory().Visible(ctx, viewer)
		if err != nil {
			return nil, err
		}
		found, err := sight.Find(ctx, text, most)
		if err != nil {
			return nil, err
		}
		people := make([]messenger.ServerPerson, 0, len(found))
		for _, one := range found {
			people = append(people, messenger.ServerPerson{ID: one.ID, Name: one.Name, Email: one.Email, Photo: one.Photo})
		}
		return people, nil
	})
	// Who a request comes from is the server's word, its proxies read as it trusts them.
	service.UseClientAddress(app.ClientAddress)
	// Which earlier address one came to is too: a program is answered there as at the server's own.
	service.UseEarlierAddress(app.EarlierAddressOf)
	// How calls come straight to a server behind a firewall is its start's to say.
	service.UseCallSettings(os.Getenv(messenger.CallsPortSetting), os.Getenv(messenger.CallsAddressSetting))
	service.UseLinkPreviews(func(ctx context.Context, userID, link string) (messenger.LinkPreview, error) {
		preview, err := app.ReadLinkPreview(ctx, userID, link)
		return messenger.LinkPreview{URL: preview.URL, Title: preview.Title, Description: preview.Description,
			SiteName: preview.SiteName, IconURL: preview.IconURL, ImageURL: preview.ImageURL}, err
	})
	// An upload's address takes a whole file in one request, as Slack's files
	// API does.
	upload := messenger.Prefix + "upload/{id}"
	app.RegisterService(app.Service{Name: messenger.Name, Title: "Messenger", Prefix: messenger.Prefix, Routes: service.Routes, BuildFiles: messenger.Prefix,
		AddressAtOutside: service.AddressAtOutside, CalledFromOutside: messenger.CalledFromOutside,
		Departure: service.Departure(), LegalHolds: messenger.HoldsInForce, WorkspaceOwners: service.WorkspaceOwners(),
		AccountChanged: service.AccountChanged, SignInsEnded: service.SignInsEnded, SignInNews: service.SignInNews, Changes: slackapi.Changes, Delivery: service.UseDelivery,
		BringIn:     service.BringIn(),
		Invitations: service.Invitations(), Standings: service.Standings(), Apps: messenger.AppRule, AppQuestion: service.AppQuestion,
		AgentAsks: messenger.AgentAsks, AgentSends: service.AgentSends, AgentReads: messenger.AgentReads, SeenOutside: service.SeenOutside,
		AppsSay: messenger.AppsSay, Shutdown: service.Shutdown, StoreTaken: service.StoreTaken, ChangedSince: messenger.ChangedSince,
		ToolGroups: messenger.ToolGroups(), NoticesTool: messenger.NoticesTool, SearchTool: messenger.SearchTool, Links: messenger.Links(),
		BodyLimits: []app.BodyLimit{{Route: "POST " + upload, Bytes: messenger.UploadMost}, {Route: "PUT " + upload, Bytes: messenger.UploadMost}},
		StartTroubles: func(ctx context.Context) []app.StartTrouble {
			troubles := []app.StartTrouble{}
			for _, one := range service.StartTroubles(ctx) {
				troubles = append(troubles, app.StartTrouble(one))
			}
			return troubles
		},
		Lines: func(ctx context.Context, userID string) []app.ServiceLine {
			lines := []app.ServiceLine{}
			for _, line := range service.Lines(ctx, userID) {
				lines = append(lines, app.ServiceLine{ID: line.ID, Name: line.Name, Path: line.Path, Icon: line.Icon,
					People: line.People, StorageBytes: line.StorageBytes, Files: line.Files})
			}
			return lines
		}})
}
