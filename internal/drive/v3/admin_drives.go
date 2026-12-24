package v3

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strings"
	"time"

	"leafen.org/leafen/internal/account"
	"leafen.org/leafen/internal/directory"
)

// The admin console's shared drives: all of the organization's, the ones
// deleted in the last 25 days among them, which the administrator may bring
// back; and moving one to another organizational unit, as Cloud Identity
// moves a shared drive's membership.

// Where the console lists the organization's shared drives, brings a
// deleted one back and moves one to another unit, as the agent's tools ask
// for them.
const (
	AdminDrivesPath       = adminDrivesListPath
	AdminDriveRestorePath = adminDrivesRestorePath
	MembershipMovePath    = orgUnitsMembershipsMovePath
)

// driveKept is how long a deleted shared drive waits to be brought back.
const driveKept = 25 * 24 * time.Hour

func (api *API) adminDriveRoutes(handle func(string, func(http.ResponseWriter, *http.Request, member))) {
	handle(adminDrivesListHTTPMethod+" "+adminDrivesListPath, api.admin(api.listAdminDrives))
	// A custom method's segment is matched whole: …/{driveId}:restore is …/{driveId}.
	handle(adminDrivesRestoreHTTPMethod+" "+strings.TrimSuffix(adminDrivesRestorePath, ":restore"), api.admin(api.restoreDrive))
	handle(orgUnitsMembershipsMoveHTTPMethod+" "+strings.TrimSuffix(orgUnitsMembershipsMovePath, ":move"), api.admin(api.moveMembership))
}

// The console's shared drives are people's: an app's place (place.go), which is
// kept as one, is none of them, and nothing here changes one.

// listAdminDrives answers the console's table of shared drives: all of them,
// or the ones the person userKey names is a member of.
func (api *API) listAdminDrives(response http.ResponseWriter, request *http.Request, person member) {
	ctx := request.Context()
	db := api.store.DB()
	units, err := api.directory.Units(ctx)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	userKey := request.URL.Query().Get("userKey")
	cutoff := time.Now().Add(-driveKept).UTC().Format(timeLayout)
	theirDomains, err := api.domainsOf(ctx, member{Identity: account.Identity{UserID: userKey}, organizationID: person.organizationID})
	if err != nil {
		writeBackendError(response, err)
		return
	}
	theirGroups, err := api.readGroupsOf(ctx, db, userKey)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	rows, err := db.QueryContext(ctx, `SELECT d.id, d.name, COALESCE(d.org_unit_id, ''), d.created_time, COALESCE(d.deleted_time, ''),
		COALESCE(m.email_address, ''), COALESCE(u.bytes, 0), COALESCE(u.items, 0)
		FROM drives d LEFT JOIN members m ON m.user_id = d.created_by LEFT JOIN usage u ON u.owner_id = '' AND u.drive_id = d.id
		WHERE d.organization_id = ? AND d.app_id IS NULL AND (? = '' AND (d.deleted_time IS NULL OR d.deleted_time >= ?)
			OR d.deleted_time IS NULL AND EXISTS (SELECT 1 FROM permissions p WHERE p.drive_id = d.id
				AND (`+theirs+` OR `+toDomains+`)))
		ORDER BY d.name COLLATE NOCASE`,
		person.organizationID, userKey, cutoff, userKey, theirGroups, theirDomains)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	type row struct {
		id, name, unit, created, deleted, creator string
		usage, items                              int64
	}
	var all []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.name, &r.unit, &r.created, &r.deleted, &r.creator, &r.usage, &r.items); err != nil {
			rows.Close()
			writeBackendError(response, err)
			return
		}
		all = append(all, r)
	}
	rows.Close()
	drives := []adminSharedDriveWire{}
	for _, r := range all {
		// In no unit, or in one that isn't there, is in the top one.
		unit, found := units.Get(r.unit)
		if !found {
			unit = units.Top()
		}
		status := "ACTIVE"
		if r.deleted != "" {
			status = "DELETED"
		}
		entry := adminSharedDriveWire{ID: r.id, Name: r.name, OrgUnitID: unit.ID, OrgUnitPath: unit.Path, Status: status,
			CreatedTime: r.created, CreatedBy: r.creator, UsageBytes: r.usage, ItemCount: r.items, DeletedTime: r.deleted}
		// Its unit's, as limitFor has it for one drive.
		if values, err := api.directory.Setting(ctx, r.unit, driveStorageLimit); err != nil {
			writeBackendError(response, err)
			return
		} else if values.Flag("limitEnabled") {
			limit := int64(values.Number("limitBytes"))
			entry.LimitBytes = &limit
		}
		drives = append(drives, entry)
	}
	writeJSON(response, http.StatusOK, written(adminSharedDriveListWire{SharedDrives: drives}))
}

// restoreDrive brings back a shared drive deleted in the last 25 days
// (POST …/sharedDrives/{id}:restore), with all it held.
func (api *API) restoreDrive(response http.ResponseWriter, request *http.Request, person member) {
	id, ok := strings.CutSuffix(request.PathValue("driveId"), ":restore")
	if !ok {
		writeError(response, http.StatusNotFound, "notFound", "Not found")
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	cutoff := time.Now().Add(-driveKept).UTC().Format(timeLayout)
	result, err := db.ExecContext(ctx, `UPDATE drives SET deleted_time = NULL WHERE id = ? AND organization_id = ? AND app_id IS NULL AND deleted_time >= ?`,
		id, person.organizationID, cutoff)
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if restored, _ := result.RowsAffected(); restored == 0 {
		writeError(response, http.StatusNotFound, "notFound", "No shared drive deleted in the last 25 days has that ID.")
		return
	}
	_, _ = db.ExecContext(ctx, `INSERT INTO changes (change_type, drive_id, removed, time) VALUES ('drive', ?, 0, ?)`, id, Now())
	api.tellLog(ctx, "RESTORE_SHARED_DRIVE", "SHARED_DRIVE_ID", id, "SHARED_DRIVE_NAME", api.driveName(ctx, id))
	writeJSON(response, http.StatusOK, written(adminSharedDriveRestoredWire{ID: id, Status: "ACTIVE"}))
}

// moveMembership moves a shared drive to another unit:
// POST orgUnits/{unit}/memberships/shared_drive;{id}:move {destinationOrgUnit}.
func (api *API) moveMembership(response http.ResponseWriter, request *http.Request, person member) {
	membership, ok := strings.CutSuffix(request.PathValue("membership"), ":move")
	id, isDrive := strings.CutPrefix(membership, "shared_drive;")
	if !ok || !isDrive {
		writeError(response, http.StatusNotFound, "notFound", "Only a shared drive's membership moves here.")
		return
	}
	var wanted membershipMoveWire
	if err := readJSON(request.Body, &wanted); err != nil {
		writeUnreadJSON(response, err)
		return
	}
	ctx := request.Context()
	db := api.store.DB()
	unit := strings.TrimPrefix(wanted.DestinationOrgUnit, "orgUnits/")
	was, _ := driveUnit(ctx, db, id)
	var result sql.Result
	err := api.directory.InUnit(ctx, unit, func(ctx context.Context) error {
		var err error
		result, err = db.ExecContext(ctx, `UPDATE drives SET org_unit_id = ? WHERE id = ? AND organization_id = ? AND app_id IS NULL`, unit, id, person.organizationID)
		return err
	})
	if errors.Is(err, directory.ErrNoUnit) {
		writeInvalid(response, "Invalid destinationOrgUnit: "+wanted.DestinationOrgUnit)
		return
	}
	if err != nil {
		writeBackendError(response, err)
		return
	}
	if moved, _ := result.RowsAffected(); moved == 0 {
		writeError(response, http.StatusNotFound, "notFound", "Shared drive not found: "+id)
		return
	}
	api.tellLog(ctx, "MOVE_SHARED_DRIVE_TO_ORG_UNIT", "SHARED_DRIVE_ID", id, "SHARED_DRIVE_NAME", api.driveName(ctx, id),
		"ORG_UNIT_NAME", api.unitPath(ctx, was), "NEW_VALUE", api.unitPath(ctx, unit))
	writeJSON(response, http.StatusOK, written(membershipMoveOperationWire{Done: true, Response: orgMembershipWire{
		Name: "orgUnits/" + unit + "/memberships/shared_drive;" + id, Type: "SHARED_DRIVE", MemberID: id}}))
}

// movableToUnit refuses a move of a shared drive that couldn't be made: a
// drive or a unit that isn't there.
func (api *API) movableToUnit(ctx context.Context, person member, id, unit string) error {
	units, err := api.directory.Units(ctx)
	if err != nil {
		return err
	}
	if _, found := units.Get(unit); !found {
		return invalid("Invalid destinationOrgUnit: orgUnits/" + unit)
	}
	var there bool
	err = api.store.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM drives WHERE id = ? AND organization_id = ? AND app_id IS NULL)`, id, person.organizationID).Scan(&there)
	if err == nil && !there {
		return &apiError{status: http.StatusNotFound, reason: "notFound", message: "Shared drive not found: " + id}
	}
	return err
}
