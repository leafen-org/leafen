package v3

import (
	"context"
	"net/http"
	"strings"
)

// What each of the drive's routes is to an app's place (place.go). A route is
// written here with whether the app's own account may ask it (runs, and guests
// for a run of someone with no account), and what a person's request on it
// shows of apps' files: nothing; what it finds as it finds the rest (shows); or
// only that they are the app's to change (tells). A route that isn't written
// here is closed both ways, and the test beside this file fails until it is:
// one added to the drive opens to no app, and shows no app's file, by itself.
//
// The administration's routes are closed together, by where they are
// (administration), and the two upload roots are written as they are made.

type placeRoute struct {
	runs, guests bool
	shows, tells bool
}

// administration is where the organization's routes answer, none of which is
// an app's or shows what is in its place.
var administration = []string{"/drive/admin/", "/drive/v1/"}

// placeRoutes are the routes by what they are to an app's place.
var placeRoutes = func() map[string]placeRoute {
	routes := map[string]placeRoute{}
	for rule, patterns := range map[placeRoute][]string{
		// The app's files: made, read, listed, changed, copied, and who sees them.
		{runs: true, guests: true, shows: true}: {
			filesGetHTTPMethod + " " + filesGetPath, filesListHTTPMethod + " " + filesListPath,
		},
		{runs: true, guests: true, tells: true}: {
			filesUpdateHTTPMethod + " " + filesUpdatePath,
		},
		{runs: true, shows: true}: {
			filesCopyHTTPMethod + " " + filesCopyPath, permissionsListHTTPMethod + " " + permissionsListPath,
		},
		{runs: true, tells: true}: {
			permissionsCreateHTTPMethod + " " + permissionsCreatePath, permissionsDeleteHTTPMethod + " " + permissionsDeletePath,
		},
		{runs: true}: append(UploadRoutes(UploadRoot),
			filesCreateHTTPMethod+" "+filesCreatePath, filesGenerateIDsHTTPMethod+" "+filesGenerateIDsPath,
		),
		// The places themselves; what a person reads, downloads and copies; what only who manages the
		// app does refuses the rest itself. An address of a file's content, its
		// picture or an archive shows what the request that gave it did.
		{shows: true}: {
			appPlacesListHTTPMethod + " " + appPlacesListPath,
			filesContentLinkHTTPMethod + " " + filesContentLinkPath, filesArchiveHTTPMethod + " " + filesArchivePath,
			captionsListHTTPMethod + " " + captionsListPath, captionsGetHTTPMethod + " " + captionsGetPath, previewPictureHTTPMethod + " " + previewPicturePath,
			previewTextHTTPMethod + " " + previewTextPath, previewPagesHTTPMethod + " " + previewPagesPath, previewPageHTTPMethod + " " + previewPagePath,
			previewStreamHTTPMethod + " " + previewStreamPath, filesEmptyTrashHTTPMethod + " " + filesEmptyTrashPath,
			filesExportHTTPMethod + " " + filesExportPath, filesDownloadHTTPMethod + " " + filesDownloadPath, operationsGetHTTPMethod + " " + operationsGetPath,
			archiveListHTTPMethod + " " + archiveListPath, editorOpenHTTPMethod + " " + editorOpenPath, editorGetHTTPMethod + " " + editorGetPath,
			drivesGetHTTPMethod + " " + drivesGetPath, "GET " + ContentPath + "{key}", "GET " + ThumbnailPath + "{key}", "GET " + ArchivePath + "{key}",
		},
		// What changes a file, or is kept beside it.
		{tells: true}: append(UploadRoutes(UploadAlias),
			commentsListHTTPMethod+" "+commentsListPath, captionsCreateHTTPMethod+" "+captionsCreatePath,
			captionsUpdateHTTPMethod+" "+captionsUpdatePath, captionsDeleteHTTPMethod+" "+captionsDeletePath,
			commentsCreateHTTPMethod+" "+commentsCreatePath, commentsGetHTTPMethod+" "+commentsGetPath,
			commentsUpdateHTTPMethod+" "+commentsUpdatePath, commentsDeleteHTTPMethod+" "+commentsDeletePath,
			repliesCreateHTTPMethod+" "+repliesCreatePath, repliesUpdateHTTPMethod+" "+repliesUpdatePath,
			repliesDeleteHTTPMethod+" "+repliesDeletePath, filesModifyLabelsHTTPMethod+" "+filesModifyLabelsPath,
			signaturePutHTTPMethod+" "+signaturePutPath, signatureRequestHTTPMethod+" "+signatureRequestPath,
			filesDeleteHTTPMethod+" "+filesDeletePath, revisionsListHTTPMethod+" "+revisionsListPath, revisionsGetHTTPMethod+" "+revisionsGetPath,
			revisionsUpdateHTTPMethod+" "+revisionsUpdatePath, revisionsDeleteHTTPMethod+" "+revisionsDeletePath,
			revisionsRestoreHTTPMethod+" "+revisionsRestorePath, approvalsStartHTTPMethod+" "+approvalsStartPath,
			permissionsGetHTTPMethod+" "+permissionsGetPath, permissionsUpdateHTTPMethod+" "+permissionsUpdatePath,
		),
		{}: {
			audienceGetHTTPMethod + " " + audienceGetPath, audienceAskHTTPMethod + " " + audienceAskPath, audienceVoteHTTPMethod + " " + audienceVotePath,
			reportsSendHTTPMethod + " " + reportsSendPath, publishedGetHTTPMethod + " " + publishedGetPath,
			publishedContentHTTPMethod + " " + publishedContentPath, reportsSendPublishedHTTPMethod + " " + reportsSendPublishedPath,
			audienceSessionsCreateHTTPMethod + " " + audienceSessionsCreatePath, audienceSessionsListHTTPMethod + " " + audienceSessionsListPath,
			audienceSessionsUpdateHTTPMethod + " " + audienceSessionsUpdatePath, repliesListHTTPMethod + " " + repliesListPath,
			repliesGetHTTPMethod + " " + repliesGetPath, commentNotificationsGetHTTPMethod + " " + commentNotificationsGetPath,
			commentNotificationsUpdateHTTPMethod + " " + commentNotificationsUpdatePath, migrationsListHTTPMethod + " " + migrationsListPath,
			migrationsCreateHTTPMethod + " " + migrationsCreatePath, migrationsGetHTTPMethod + " " + migrationsGetPath,
			migrationsUpdateHTTPMethod + " " + migrationsUpdatePath, migrationsDeleteHTTPMethod + " " + migrationsDeletePath,
			migrationsStartLineHTTPMethod + " " + migrationsStartLinePath, migrationsShareHTTPMethod + " " + migrationsSharePath,
			migrationsReportHTTPMethod + " " + migrationsReportPath, editNotificationsGetHTTPMethod + " " + editNotificationsGetPath,
			editNotificationsUpdateHTTPMethod + " " + editNotificationsUpdatePath, editorUntouchedHTTPMethod + " " + editorUntouchedPath,
			importsListHTTPMethod + " " + importsListPath, importsCreateHTTPMethod + " " + importsCreatePath, importsGetHTTPMethod + " " + importsGetPath,
			importsDismissHTTPMethod + " " + importsDismissPath, importsStopHTTPMethod + " " + importsStopPath, importsResumeHTTPMethod + " " + importsResumePath,
			importsFailuresHTTPMethod + " " + importsFailuresPath, importsArchiveHTTPMethod + " " + importsArchivePath,
			importsFinishHTTPMethod + " " + importsFinishPath, importsDoorHTTPMethod + " " + importsDoorPath, importsCheckHTTPMethod + " " + importsCheckPath,
			importsSharesHTTPMethod + " " + importsSharesPath, importsShareHTTPMethod + " " + importsSharePath,
			importsFoldersHTTPMethod + " " + importsFoldersPath, importsGuideHTTPMethod + " " + importsGuidePath,
			doorArchiveStateHTTPMethod + " " + doorArchiveStatePath, doorArchiveHTTPMethod + " " + doorArchivePath, doorListHTTPMethod + " " + doorListPath,
			doorListPostHTTPMethod + " " + doorListPostPath, doorNeededHTTPMethod + " " + doorNeededPath, importsContentHTTPMethod + " " + importsContentPath,
			doorDavPath, labelsListHTTPMethod + " " + labelsListPath, labelsCreateHTTPMethod + " " + labelsCreatePath, labelsGetHTTPMethod + " " + labelsGetPath,
			labelsDeleteHTTPMethod + " " + labelsDeletePath, labelsDeltaHTTPMethod + " " + strings.TrimSuffix(labelsDeltaPath, ":delta"),
			labelsPermissionsListHTTPMethod + " " + labelsPermissionsListPath, labelsPermissionsCreateHTTPMethod + " " + labelsPermissionsCreatePath,
			labelsPermissionsDeleteHTTPMethod + " " + labelsPermissionsDeletePath, filesListLabelsHTTPMethod + " " + filesListLabelsPath,
			versionsListHTTPMethod + " " + versionsListPath, versionsDaysHTTPMethod + " " + versionsDaysPath, versionsReachHTTPMethod + " " + versionsReachPath,
			versionsRestoreHTTPMethod + " " + versionsRestorePath, searchesListHTTPMethod + " " + searchesListPath,
			searchesKeepHTTPMethod + " " + searchesKeepPath, searchesForgetHTTPMethod + " " + searchesForgetPath, PagesRoute,
			signatureGetHTTPMethod + " " + signatureGetPath, signatureSignHTTPMethod + " " + signatureSignPath,
			signatureDeclineHTTPMethod + " " + signatureDeclinePath, signatureCancelHTTPMethod + " " + signatureCancelPath,
			teamDrivesListHTTPMethod + " " + teamDrivesListPath, teamDrivesCreateHTTPMethod + " " + teamDrivesCreatePath,
			teamDrivesGetHTTPMethod + " " + teamDrivesGetPath, teamDrivesUpdateHTTPMethod + " " + teamDrivesUpdatePath,
			teamDrivesDeleteHTTPMethod + " " + teamDrivesDeletePath, aboutGetHTTPMethod + " " + aboutGetPath, "GET " + VaultExportPath + "{key}",
			"GET " + VaultFoundPath + "{key}", "GET " + TakeoutPath, DavRoot, "POST " + TakeoutPath, "GET " + TakeoutPath + "/{key}",
			activityQueryHTTPMethod + " " + activityQueryPath, approvalsListHTTPMethod + " " + approvalsListPath, approvalsGetHTTPMethod + " " + approvalsGetPath,
			approvalsApproveHTTPMethod + " " + strings.TrimSuffix(approvalsApprovePath, ":approve"), filesWatchHTTPMethod + " " + filesWatchPath,
			changesWatchHTTPMethod + " " + changesWatchPath, channelsStopHTTPMethod + " " + channelsStopPath, appsListHTTPMethod + " " + appsListPath,
			appsGetHTTPMethod + " " + appsGetPath, "POST " + BatchPath, "POST " + BatchAlias,
			permissionsWithoutAccessHTTPMethod + " " + permissionsWithoutAccessPath, viewHistoryGetHTTPMethod + " " + viewHistoryGetPath,
			viewHistorySetHTTPMethod + " " + viewHistorySetPath, accessProposalsListHTTPMethod + " " + accessProposalsListPath,
			accessProposalsGetHTTPMethod + " " + accessProposalsGetPath, accessProposalsCreateHTTPMethod + " " + accessProposalsCreatePath,
			accessProposalsResolveHTTPMethod + " " + strings.TrimSuffix(accessProposalsResolvePath, ":resolve"),
			permissionsInvitationHTTPMethod + " " + permissionsInvitationPath, lettersSendHTTPMethod + " " + lettersSendPath,
			filesReportHTTPMethod + " " + filesReportPath, spamDeleteAllHTTPMethod + " " + spamDeleteAllPath, spamDeleteHTTPMethod + " " + spamDeletePath,
			blockedListHTTPMethod + " " + blockedListPath, blockedCreateHTTPMethod + " " + blockedCreatePath, blockedDeleteHTTPMethod + " " + blockedDeletePath,
			"GET " + Root + "pictures/{mark}", peopleListHTTPMethod + " " + peopleListPath, inboxListHTTPMethod + " " + inboxListPath,
			drivesListHTTPMethod + " " + drivesListPath, drivesCreateHTTPMethod + " " + drivesCreatePath, drivesUpdateHTTPMethod + " " + drivesUpdatePath,
			drivesDeleteHTTPMethod + " " + drivesDeletePath, drivesHideHTTPMethod + " " + drivesHidePath, drivesUnhideHTTPMethod + " " + drivesUnhidePath,
			changesGetStartPageTokenHTTPMethod + " " + changesGetStartPageTokenPath, changesListHTTPMethod + " " + changesListPath,
			settingsGetHTTPMethod + " " + settingsGetPath, settingsUpdateHTTPMethod + " " + settingsUpdatePath, templatesListHTTPMethod + " " + templatesListPath,
			templatesSubmitHTTPMethod + " " + templatesSubmitPath, templatesUpdateHTTPMethod + " " + templatesUpdatePath,
			templatesRemoveHTTPMethod + " " + templatesRemovePath, templateCategoriesCreateHTTPMethod + " " + templateCategoriesCreatePath,
			templateCategoriesRenameHTTPMethod + " " + templateCategoriesRenamePath, templateCategoriesDeleteHTTPMethod + " " + templateCategoriesDeletePath,
			defaultTemplatesListHTTPMethod + " " + defaultTemplatesListPath, defaultTemplatesPublishHTTPMethod + " " + defaultTemplatesPublishPath,
			defaultTemplatesSyncHTTPMethod + " " + defaultTemplatesSyncPath, defaultTemplatesMineHTTPMethod + " " + defaultTemplatesMinePath,
			outsideEditorsListHTTPMethod + " " + outsideEditorsListPath, outsideEditorsCreateHTTPMethod + " " + outsideEditorsCreatePath,
			outsideEditorsUpdateHTTPMethod + " " + outsideEditorsUpdatePath, outsideEditorsDeleteHTTPMethod + " " + outsideEditorsDeletePath,
			workspacesListHTTPMethod + " " + workspacesListPath, workspacesCreateHTTPMethod + " " + workspacesCreatePath,
			workspacesUpdateHTTPMethod + " " + workspacesUpdatePath, workspacesDeleteHTTPMethod + " " + workspacesDeletePath,
			workspacesListFilesHTTPMethod + " " + workspacesListFilesPath, workspacesAddFileHTTPMethod + " " + workspacesAddFilePath,
			workspacesRemoveFileHTTPMethod + " " + workspacesRemoveFilePath, Root, UploadRoot, UploadAlias,
		},
	} {
		for _, pattern := range patterns {
			routes[pattern] = rule
		}
	}
	return routes
}()

// placeRouteOf is what a route is to an app's place, and whether that is
// written.
func placeRouteOf(pattern string) (placeRoute, bool) {
	if route, written := placeRoutes[pattern]; written {
		return route, true
	}
	_, path, found := strings.Cut(pattern, " ")
	if !found {
		path = pattern
	}
	for _, root := range administration {
		if strings.HasPrefix(path, root) {
			return placeRoute{}, true
		}
	}
	return placeRoute{}, false
}

type placeRouteKey struct{}

// onPlaceRoute marks a request with what its route is to an app's place, as the
// drive's mux hands it on.
func onPlaceRoute(pattern string, handler func(http.ResponseWriter, *http.Request)) func(http.ResponseWriter, *http.Request) {
	route, _ := placeRouteOf(pattern)
	return func(response http.ResponseWriter, request *http.Request) {
		handler(response, request.WithContext(context.WithValue(request.Context(), placeRouteKey{}, route)))
	}
}

// AppFilesParam is the parameter by which one of the drive's screens says it
// shows installed apps' files and knows them for what they are. A screen that
// doesn't — a picker of files, a window of an earlier version — is answered
// as if there were none.
const AppFilesParam = "leafenAppFiles"

// doorOf is what a person's request shows of apps' places: nothing, but on a
// route that does, for the person signed in at a screen that asks for them. A
// key, an app password and an app that acts as them are no one at a screen.
func doorOf(request *http.Request, person member) *appDoor {
	route, _ := request.Context().Value(placeRouteKey{}).(placeRoute)
	atScreen := person.SessionID != "" && person.ConnectionID == "" && person.PasswordID == "" && person.App.ID == ""
	if !atScreen || person.domainAdmin || !route.shows && !route.tells || request.URL.Query().Get(AppFilesParam) != "true" {
		return nil
	}
	return &appDoor{told: route.tells}
}
