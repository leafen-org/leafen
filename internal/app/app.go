package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

const apiRoot = "/api/leafen/v1"

// workspaceDataConnections is how many read connections the data database
// keeps, all staying open between bursts: a new connection reads Leafen's
// whole schema first, so a burst that opened many made everything wait —
// concurrent searches took turns with the pool's default fifteen idle, and
// hundreds of tabs reconnecting after a restart waited four seconds behind
// the connections opened under them — while SQLite here gains little from
// more connections at once (2026-10-14 measurements).
const workspaceDataConnections = 32

// New is the Leafen server, keeping its data where its command line says
// ("data" beside it unless --dir names another folder).
func New() *pocketbase.PocketBase {
	return NewWithDataDir("data")
}

// NewWithDataDir is the Leafen server keeping its data in the given folder
// unless its command line names another, as the packaged client runs it:
// the data folder is settled from the process's own arguments before any
// command runs.
func NewWithDataDir(dataDir string) *pocketbase.PocketBase {
	pb := pocketbase.NewWithConfig(pocketbase.Config{
		DefaultDataDir:  dataDir,
		HideStartBanner: true,
		// Idle ones still close after three minutes; a small server keeps
		// fewer (memory_plan.go).
		DataMaxOpenConns: dataReadConnections(),
		DataMaxIdleConns: dataReadConnections(),
		// Data connections keep their statements compiled (sqlite_statement_cache.go).
		DBConnect: pocketBaseDBConnect,
	})
	// What a call first makes and keeps writes as the server (server_own_app.go).
	keepServerOwnApp(pb)
	setupOpenMode := strings.TrimSpace(os.Getenv(setupOpenModeEnvironment))
	if setupOpenMode == "" {
		setupOpenMode = setupOpenModeBackground
	}
	pb.RootCmd.PersistentFlags().StringVar(
		&setupOpenMode,
		"setup-open",
		setupOpenMode,
		"first-run setup URL handling: background or print",
	)
	registerDataWork(pb)
	registerServiceFilesClose(pb)
	registerSQLiteLookaside(pb)
	registerWALCheckpoints(pb)
	registerWriteConnectionGate(pb)
	registerPendingRestore(pb)
	registerRetiredProductDataRefusal(pb)
	registerServerDataLock(pb)
	registerReleaseKeyCheck(pb)
	registerSQLitePlannerStatistics(pb)
	// The clock's jobs stop with the server (server_background.go).
	ownServerClock(pb)
	registerProductSchema(pb)
	registerSetupState(pb)
	// Bound after the schema so the statements the migrations run are traced.
	registerSQLTrace(pb)
	jobs := newDurableJobRunner(pb)
	jobs.fillPagesBringIn()
	pb.Store().Set(durableJobRunnerStoreKey, jobs)
	notionRetention := newNotionImportRetentionRunner(pb)
	pb.Store().Set(notionImportRetentionRunnerStoreKey, notionRetention)
	blockTrashRetention := newRecoverableBlockTrashRetentionRunner(pb)
	pb.Store().Set(recoverableBlockTrashRetentionRunnerStoreKey, blockTrashRetention)
	fileText := newFileTextRunner(pb)
	pb.Store().Set(fileTextRunnerStoreKey, fileText)
	authSessionCleanup := newAuthSessionCleanupRunner(pb)
	signInEnds := &signInEndsFollower{}
	readConnectionsKept := newReadConnectionsKeeper(pb)
	pb.Store().Set(authSessionCleanupRunnerStoreKey, authSessionCleanup)
	pageInteractionRetention := newPageInteractionRetentionRunner(pb)
	pb.Store().Set(pageInteractionRetentionRunnerKey, pageInteractionRetention)
	pageAnalyticsRetention := newPageAnalyticsRetentionRunner(pb)
	pb.Store().Set(pageAnalyticsRetentionRunnerStoreKey, pageAnalyticsRetention)
	notificationMaterialization := newCommentNotificationMaterializationRunner(pb)
	pb.Store().Set(commentNotificationMaterializationRunnerStoreKey, notificationMaterialization)
	notificationEmails := newNotificationEmailRunner(pb)
	pb.Store().Set(notificationEmailRunnerStoreKey, notificationEmails)
	// The server's delivery, its desktop pushes and each service's outboxes
	// (delivery_wiring.go).
	deliveries := newDocumentsDelivery(pb)
	deliveries.server.Run(deliveries.push)
	pb.Store().Set(deliveryStoreKey, deliveries)
	handServicesDelivery(deliveries.server)
	// Links between services read this server (service_links.go).
	serveServiceLinks(pb)
	slackNotifications := newSlackNotificationRunner(pb)
	pb.Store().Set(slackNotificationRunnerStoreKey, slackNotifications)
	eventWebhooks := newEventWebhookRunner(pb)
	pb.Store().Set(eventWebhookRunnerStoreKey, eventWebhooks)
	notificationDigests := newNotificationDigestRunner(pb)
	pb.Store().Set(notificationDigestRunnerStoreKey, notificationDigests)
	reminders := newReminderRunner(pb)
	pb.Store().Set(reminderRunnerStoreKey, reminders)
	peopleGuestRows := newPeopleGuestRowsRunner(pb)
	bootstrapVisibilityProjection := newBootstrapVisibilityProjectionRunner(pb)
	pb.Store().Set(bootstrapVisibilityProjectionRunnerStoreKey, bootstrapVisibilityProjection)
	publicShareGraphUpkeep := newPublicShareGraphUpkeepRunner(pb)
	pb.Store().Set(publicShareGraphUpkeepRunnerStoreKey, publicShareGraphUpkeep)
	wikiVerification := newWikiVerificationRunner(pb, serverWikiVerificationEmail{app: pb})
	pb.Store().Set(wikiVerificationRunnerStoreKey, wikiVerification)
	mcpCredentialRegistry := newMCPCredentialRegistryLifecycle(pb)
	pb.Store().Set(mcpCredentialRegistryStoreKey, mcpCredentialRegistry)
	mcpSSESessions := newMCPSSESessionRuntime(pb)
	mcpCredentialRegistry.bindSSESessionRuntime(mcpSSESessions)
	urlMetadata := newURLMetadataService(newURLMetadataFetcher())
	administratorMutations := newAdministratorMutationLifecycle()
	fileMaintenance := newProductFileMaintenanceRunner(pb)
	pb.Store().Set(productFileMaintenanceRunnerStoreKey, fileMaintenance)
	notionFileUploadImport := newNotionFileUploadImportRunner(pb)
	pb.Store().Set(notionFileUploadImportRunnerStoreKey, notionFileUploadImport)
	fileManualCleanup := newProductFileManualCleanupRunner(pb, fileMaintenance)
	pb.Store().Set(productFileManualCleanupRunnerStoreKey, fileManualCleanup)
	releaseManifest := newReleaseManifestRunner(pb)
	pb.Store().Set(releaseManifestRunnerStoreKey, releaseManifest)
	scheduledBackups := newScheduledBackupRunner(pb)
	pb.Store().Set(scheduledBackupRunnerStoreKey, scheduledBackups)
	replication := newReplicationRunner(pb)
	pb.Store().Set(replicationRunnerStoreKey, replication)
	registerReplication(pb, replication)
	registerDatabaseAutomationScheduleCron(pb, jobs)

	ygoPersistence := newPocketBaseYgoPersistence(pb)
	pb.Store().Set(ygoPersistenceStoreKey, ygoPersistence)
	databaseMutationDeletion := newDatabaseMutationDeletionRunner(pb, ygoPersistence)
	pb.Store().Set(databaseMutationDeletionRunnerStoreKey, databaseMutationDeletion)
	databasePropertyConversion := newDatabasePropertyConversionRunner(pb, ygoPersistence)
	pb.Store().Set(databasePropertyConversionRunnerStoreKey, databasePropertyConversion)
	databaseRelationPairs := newDatabaseRelationPairRunner(pb, ygoPersistence)
	pb.Store().Set(databaseRelationPairRunnerStoreKey, databaseRelationPairs)
	databaseUniqueIDs := newDatabaseUniqueIDRunner(pb, ygoPersistence)
	pb.Store().Set(databaseUniqueIDRunnerStoreKey, databaseUniqueIDs)
	peopleValueInvitees := newPeopleValueInviteeRunner(pb, ygoPersistence)
	pb.Store().Set(peopleValueInviteeRunnerStoreKey, peopleValueInvitees)
	databaseSprints := newDatabaseSprintRunner(pb, ygoPersistence)
	pb.Store().Set(databaseSprintRunnerStoreKey, databaseSprints)
	searchIndexer := newWorkspaceSearchIndexer(pb)
	pb.Store().Set(workspaceSearchIndexerStoreKey, searchIndexer)
	jobs.bindYgoPersistence(ygoPersistence)
	ygoPersistence.bindJobNotifier(jobs.notify)
	ygoCompaction := newYgoCompactionRunner(pb, ygoPersistence)
	collaboration := newCollaborationServer(ygoPersistence)
	roomAuthorization := newYgoRoomAuthorization(pb, collaboration)
	pb.Store().Set(workspaceRoomsStoreKey, workspaceRoomInvalidator(roomAuthorization))
	pb.Store().Set(ygoRoomAuthorizationStoreKey, roomAuthorization)
	jobs.bindRoomInvalidator(roomAuthorization)
	blockTrashRetention.bindRoomInvalidator(roomAuthorization)
	pageDeletions := newPageDeletionRunner(pb, workspaceRoomInvalidator(roomAuthorization))
	roomAuthorization.bindPersistenceSettlement(ygoPersistence.settlement)
	collaboration.Authorize = roomAuthorization.Authorize
	collaboration.OnFirstPeer = roomAuthorization.OnFirstPeer
	collaboration.OnLastPeer = roomAuthorization.OnLastPeer
	collaboration.OnPeerUpdate = roomAuthorization.OnPeerUpdate
	collaboration.OnUnloadDocument = func(_ context.Context, room string) { lettersInRooms.closed(room) }

	// The app platform's background work, stopped before the database closes.
	appPlatformShutdown := func(context.Context) error { return nil }
	pb.OnServe().BindFunc(func(event *core.ServeEvent) error {
		event.InstallerFunc = nativeInstaller(setupOpenMode)
		// The data's read pool opens no more connections than it keeps while
		// what starts below reads all at once (sqlite_read_connections_kept.go).
		readConnectionsKept.Hold()
		noteServerBuildStart(event.App)
		letGoOfPassedMigrationRecoveryPoints(event.App)
		warnUnenforcedOrganizationPolicies(event.App)
		warnServicesSettingMistakes(event.App)
		warnBackupsOff(event.App)
		settleEarlierOwnerElsewhere(event.App)
		if err := registerMemoryPressure(event); err != nil {
			return err
		}
		// JSON answers say they are UTF-8 (response_json_charset.go).
		registerResponseJSONCharset(event)
		registerAPIErrorForm(event)
		// Once the server is stopping, requests are told so (server_stopping.go),
		// and the writes of those under way stop with it (request_write_stop.go).
		registerServerStoppingAnswer(event)
		registerRequestWriteStop(event)
		registerRequestLimits(event)
		registerRequestBodyLimit(event)
		registerRequestAdmission(event)
		registerResponseCompression(event)
		if err := registerDataEpochGuard(event); err != nil {
			return err
		}
		registerClientHeaderExposure(event)
		registerServerMark(event)
		registerBootstrapVisibilityProjectionWake(event, bootstrapVisibilityProjection)
		registerPublicShareGraphUpkeepWake(event, publicShareGraphUpkeep)
		event.Router.BindFunc(hidePocketBaseProductSurfaces)
		event.Router.BindFunc(refusePeopleComeBack)
		event.Router.BindFunc(redactRequestLogQuery)
		registerRequestLogPolicy(event)
		registerNetworkProxy(event)
		registerOutwardConnections(event)
		registerNativeIDAliases(event)
		keepPocketBaseDefaults(event)
		registerUserKeyAuthentication(event)
		registerNamesGiven(event)
		registerPersonRequestLanguage(event)
		registerNativeOperationDispatcher(event)
		registerReadBatchRoute(event)
		registerBrowserSessionAuthority(event)
		registerSendsAnsweredOnce(event)
		registerRouteClassBoundary(event)
		registerWriteLane(event)
		registerOrganizationUserKeyPolicyRoutes(event)
		registerEventWebhookRoutes(event)
		registerAppRegistrationRoutes(event)
		registerWorkspaceAppRoutes(event)
		registerAppPlatformRoutes(event)
		registerOrganizationAppRoutes(event)
		registerMCPServiceRoutes(event)
		appPlatformShutdown = startAppPlatformUpkeep(event.App)
		registerViewLinkRoutes(event)
		registerTakeLinkRoutes(event)
		registerPublicTakeRoutes(event)
		registerBringInRoutes(event)
		registerHeldThingRoutes(event)
		registerSharedListRoutes(event)
		registerAccessRequestRoutes(event)
		registerAuthRoutes(event)
		registerOrganizationAuditRoutes(event)
		registerAuthAuditRoutes(event)
		registerPageFileSaveRoutes(event)
		registerPageFileBringRoutes(event)
		registerPageRowFileSaveRoutes(event)
		registerAdministratorRoutes(event, administratorMutations)
		registerAdministratorAccountRoutes(event)
		registerAdministratorInstanceReportRoutes(event)
		registerAdministratorBackupRoutes(event, jobs)
		registerScheduledBackupRoutes(event)
		registerPersonStepRoutes(event)
		registerInstanceProductExportRoutes(event, jobs)
		registerDatabaseMutationDeletionRoutes(event)
		registerDatabasePropertyConversionRoutes(event, ygoPersistence)
		registerDatabaseDataSourceRoutes(event, ygoPersistence)
		registerDeletedDatabaseRoutes(event)
		registerDataSourceMentionPreviewRoute(event)
		registerDataSourcePageNamesRoute(event)
		registerWorkspacePermissionGroupRoutes(event)
		registerWorkspacePermissionGroupDetailRoutes(event)
		registerDatabaseStarterRoutes(event, ygoPersistence)
		registerDatabasePropertyTrashRoutes(event, ygoPersistence)
		registerProductRoutes(event, jobs, roomAuthorization, ygoPersistence)
		registerCollaborationStorageStatusRoute(event, ygoPersistence)
		registerCollaborationStateVectorRoute(event)
		registerInteractiveAutomationRoutes(event, ygoPersistence)
		registerMCPRoutes(event, mcpSSESessions)
		registerNotionAdminAPIRoutes(event, jobs)
		registerNotionCompatibilityRoutes(event, ygoPersistence)
		registerNotionAdminTokenRoutes(event)
		registerURLMetadataRoutes(event, urlMetadata)
		registerHealthRoutes(event)
		registerOpenedTabRoutes(event)
		registerLiveLineRoutes(event)
		registerServerVersionRoute(event)
		registerCommercialLicenseRoutes(event)
		event.Router.GET(apiRoot+"/collaboration/{room}", func(request *core.RequestEvent) error {
			roomAuthorization.ServeHTTP(request.Response, request.Request)
			return nil
		})
		// The same for every other method: an API path no route answers says
		// so in the API's own shape, not the framework's (2026-11-07: a POST
		// to one answered {"data":{},"message":…}).
		for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			event.Router.Route(method, apiRoot+nativeMissingRoutePath, func(request *core.RequestEvent) error {
				return apiError(request, http.StatusNotFound, errorCodeAPIRouteNotFound, "This server has no such API.")
			})
		}
		// The services beside the documents, under their own paths (service_routes.go).
		registerServiceRoutes(event)
		// The app passwords of the apps and of the services that take them (app_platform_passwords.go).
		registerAppPasswordRoutes(event)
		// The app's own pages and build files, under every route above (web_app_route.go).
		registerWebAppRoute(event)
		if err := event.Next(); err != nil {
			return err
		}
		// The pages' doors in front of the routes just built (pages_compatibility_doors.go).
		keepRootRoutes(event) // root_names.go
		servePagesCompatibilityDoors(event)
		markTryingPages(event)
		// The live connections a proxy stopped, by plain requests (live_line.go).
		serveLiveLineDoor(event)
		// Every route is registered by now.
		if err := checkRouteClasses(event.App, event.Router); err != nil {
			return err
		}
		logReadKeyWritesHeld(event.App, event.Router)
		jobs.Start()
		notionRetention.Start()
		blockTrashRetention.Start()
		authSessionCleanup.Start()
		pageInteractionRetention.Start()
		pageAnalyticsRetention.Start()
		notificationMaterialization.Start()
		notificationEmails.Start()
		deliveries.server.Start()
		slackNotifications.Start()
		eventWebhooks.Start()
		notificationDigests.Start()
		reminders.Start()
		peopleGuestRows.Start()
		databaseSprints.Start()
		pageDeletions.Start()
		searchIndexer.Start()
		// Graph reads' snapshots read from a pool of their own (read_snapshot.go).
		if pool, err := openReadSnapshotPool(pb); err != nil {
			pb.Logger().Warn("read snapshot pool unavailable; reads use transactions", "error", err)
		} else {
			pb.Store().Set(readSnapshotPoolStoreKey, pool)
		}
		// The MCP SQL tool's statements read on connections of their own (database_sql_query_connection.go).
		openDatabaseSQLReadPool(pb)
		// The data's read pools keep connections open, the snapshots' held as
		// the data's is for the server's first minute (sqlite_read_connections_kept.go).
		readConnectionsKept.Start()
		bootstrapVisibilityProjection.Start()
		publicShareGraphUpkeep.Start()
		wikiVerification.Start()
		mcpCredentialRegistry.Start()
		fileMaintenance.Start()
		fileText.Start()
		notionFileUploadImport.Start()
		fileManualCleanup.Start()
		releaseManifest.Start()
		scheduledBackups.Start()
		ygoCompaction.Start()
		// Text the last run left in the data folder is saved (ygo_persistence_settlement_files.go).
		ygoPersistence.settlement.Resume()
		databaseMutationDeletion.Start()
		databasePropertyConversion.Start()
		databaseRelationPairs.Start()
		databaseUniqueIDs.Start()
		peopleValueInvitees.Start()
		roomAuthorization.StartAccessRecheck()
		// Sign-ins the command line ends reach open screens (sign_in_ends_follow.go).
		signInEnds.Start(event.App)
		startOrganizationComponents()
		// What requests left to do when the server last stopped goes on (product_afterwork_kept.go).
		resumeProductAfterwork(event.App)
		// Its data files are checked behind it, once (data_damage.go).
		startDataDamageCheck(event.App)
		// The administrators hear once of the accounts only they can place (account_belongings_notice.go).
		tellAccountsUnplaced(event.App)
		// What Leafen reviewed of what people share by a link (shared_list_fetch.go).
		registerSharedList(event)
		return nil
	})

	pb.OnTerminate().Bind(&hook.Handler[*core.TerminateEvent]{
		Id:       "leafenProductShutdown",
		Priority: -10000,
		Func: func(event *core.TerminateEvent) error {
			// Requests that come from here on are told the server is busy,
			// and those under way that fail are the server's, not their
			// clients' (server_stopping.go). One stopped already stops
			// nothing again: the server ends once, by whichever of a stop
			// and a start again began first (server_restart.go).
			if !serverEndBegins(event) {
				return serverEndingAlready(event)
			}
			// Nor does the server's clock begin a job (server_background.go).
			event.App.Cron().Stop()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			// When each kind of write is stopped, in order (shutdown.go).
			stop := serverStopOf(ctx)
			// The tunnel closes first, so no one outside reaches a closing server.
			serverTunnelOf(event.App).stopFollowing()
			serverTunnelOf(event.App).stop()
			// The collaboration's writes and the requests' under way get until
			// half the time to end; those still running are then stopped.
			requestWritesStopped := make(chan struct{})
			go func() {
				defer close(requestWritesStopped)
				// A defect in it is logged; the stop goes on (panic_guard.go).
				runGuarded(event.App, "request writes stop", func() { stopRequestWrites(ctx, event.App, stop) })
			}()
			ygoPersistence.beginShutdown(ctx, stop)
			<-requestWritesStopped
			// Waits for the write connection end once the writes the stop
			// ends were stopped, the background's among them (sqlite_write_gate.go).
			closeWriteConnectionWaits(event.App, stop.waits)
			collaborationShutdown := func(ctx context.Context) error {
				err := collaboration.Shutdown(ctx)
				if err != nil {
					err = fmt.Errorf("%s: %w", errorCodeYgoShutdown, err)
				}
				// What the rooms' last writes left waiting is saved after them.
				return errors.Join(err, ygoPersistence.settlement.Shutdown(ctx))
			}
			// The organization module's runners stop before the core's.
			organizationErr := shutdownOrganizationComponents(ctx)
			shutdownErr := shutdownProductComponents(
				ctx,
				// The services' requests under way end and write what is theirs to
				// their own files, while the listener still answers them (service_shutdown.go).
				shutdownServices,
				// Work requests left to do ends first, while the database is open.
				productAfterworkOf(event.App).Shutdown,
				// The background work no runner owns (server_background.go).
				serverBackgroundOf(event.App).Shutdown,
				administratorMutations.Shutdown,
				jobs.Shutdown,
				notionRetention.Shutdown,
				blockTrashRetention.Shutdown,
				fileText.Shutdown,
				authSessionCleanup.Shutdown,
				signInEnds.Shutdown,
				lastWriteMayBeLost(event.App, "login sessions' last uses", writeAuthSessionUses),
				pageInteractionRetention.Shutdown,
				pageAnalyticsRetention.Shutdown,
				notificationMaterialization.Shutdown,
				notificationEmails.Shutdown,
				deliveries.server.Shutdown,
				slackNotifications.Shutdown,
				eventWebhooks.Shutdown,
				notificationDigests.Shutdown,
				reminders.Shutdown,
				peopleGuestRows.Shutdown,
				databaseSprints.Shutdown,
				pageDeletions.Shutdown,
				searchIndexer.Shutdown,
				readConnectionsKept.Shutdown,
				closeReadSnapshotPool(event.App),
				closeDatabaseSQLReadPool(event.App),
				bootstrapVisibilityProjection.Shutdown,
				publicShareGraphUpkeep.Shutdown,
				wikiVerification.Shutdown,
				mcpSSESessions.Shutdown,
				mcpCredentialRegistry.Shutdown,
				urlMetadata.Shutdown,
				notionFileUploadImport.Shutdown,
				fileManualCleanup.Shutdown,
				fileMaintenance.Shutdown,
				releaseManifest.Shutdown,
				scheduledBackups.Shutdown,
				databaseMutationDeletion.Shutdown,
				databasePropertyConversion.Shutdown,
				databaseRelationPairs.Shutdown,
				databaseUniqueIDs.Shutdown,
				peopleValueInvitees.Shutdown,
				roomAuthorization.ShutdownAccessRecheck,
				func(ctx context.Context) error { return appPlatformShutdown(ctx) },
				ygoCompaction.Shutdown,
				collaborationShutdown,
			)
			// The rooms have closed: the lines that carried them end, which
			// their screens hear while the listener still answers (live_line.go).
			stopLiveLines(event.App)
			// The requests' writes still running end, and their requests are
			// answered, before the listener closes (request_write_stop.go).
			endRequestWrites(ctx, event.App)
			// The read log writes what it gathered once the rest has stopped
			// reading, before the replica's last sending (read_log_buffer.go).
			readLogErr := closeReadLog(event.App)
			if readLogErr != nil {
				readLogErr = fmt.Errorf("leafen read log: the reads gathered were not written as the server stopped: %w", readLogErr)
			}
			// The replica stops last, once nothing else writes, so the last
			// changes go out before the database closes: the database's, then
			// the files' (replica_session_stop.go).
			// The database's log stays for the replica's next start (replica_log_kept.go).
			closeKeptLog := keepReplicaLog(event.App)
			replicationCtx, cancelReplication := context.WithTimeout(context.Background(), 5*time.Second)
			replicationErr := replication.Shutdown(replicationCtx)
			cancelReplication()
			nextErr := event.Next()
			closeKeptLog()
			return errors.Join(
				organizationErr,
				shutdownErr,
				readLogErr,
				replicationErr,
				nextErr,
			)
		},
	})

	registerCommands(pb)
	attachOrganizationModules(pb)
	return pb
}

func bearerToken(request *http.Request) string {
	value := request.Header.Get("Authorization")
	prefix, token, ok := strings.Cut(value, " ")
	if !ok || !strings.EqualFold(prefix, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}
