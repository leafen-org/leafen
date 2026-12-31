package app

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/google/uuid"

	"leafen.org/leafen/internal/bringin"
	"leafen.org/leafen/internal/meant"
)

// The pages of what someone shared come in as a Leafen file does, by the same
// import: the part's bytes are put where an import reads them, the import is
// started once, by a name of the part's own, and each turn after asks how it
// goes. What it makes stays unseen until it is all in, and everything in it
// that reaches outside is shut (pages_bring_in_gate.go). An import stopped with
// the server goes on by itself, as any does.

const (
	// broughtCopyTurnBytes is how much of a part a turn puts in its place.
	broughtCopyTurnBytes = 64 << 20
	broughtPagesRest     = time.Second
)

// broughtPagesState is where the bringing in of a part is: its bytes on their
// way to their place, or, once they are there, its import's to say.
type broughtPagesState struct {
	Copied int64  `json:"copied,omitempty"`
	Hash   string `json:"hash,omitempty"`
}

// broughtPagesRef is what a part became.
type broughtPagesRef struct {
	Workspace string   `json:"workspace"`
	Pages     []string `json:"pages"`
	// Made says the workspace was made for them.
	Made bool `json:"made,omitzero"`
}

// A part of the pages' is looked through with no server running too: `leafen
// share check` opens no data folder.
func init() { pagesBringIn.Look = lookAtBroughtPages }

// fillPagesBringIn has the pages do their part of what goes from one Leafen to
// another by a link (service_bring_in.go).
func (r *durableJobRunner) fillPagesBringIn() {
	pagesBringIn.Places = r.broughtPagesPlaces
	pagesBringIn.Bring = r.bringPages
	pagesBringIn.Undo = r.undoBroughtPages
}

// broughtPagesJobID names the import of a part, the same each time it is asked
// for.
func broughtPagesJobID(bringInID string, part int) string {
	return "bring-in-" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(bringInID+"\x00"+string(broughtJSON(part)))).String()
}

func (r *durableJobRunner) bringPages(ctx context.Context, bringing bringin.Bringing) (bringin.Turn, error) {
	jobID := broughtPagesJobID(bringing.ID, bringing.Part.N)
	job, err := loadStoredJob(r.app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) {
		return r.startBroughtPages(bringing, jobID)
	}
	if err != nil {
		return bringin.Turn{}, err
	}
	return r.broughtPagesTurn(bringing, job)
}

func broughtPagesNext(state broughtPagesState, turn bringin.Turn) bringin.Turn {
	turn.State = broughtJSON(state)
	return turn
}

// startBroughtPages puts the part's bytes where its import reads them, some
// each turn, and starts it once they are all there.
func (r *durableJobRunner) startBroughtPages(bringing bringin.Bringing, jobID string) (bringin.Turn, error) {
	workspaceID, place, placed := broughtPlaceOf(bringing.Place)
	wholeWorkspace := bringing.Part.Kind == bringin.KindWorkspace
	if !placed && !wholeWorkspace {
		return bringin.Turn{}, refuseBroughtPages(errorCodePermissionDenied, meant.PagesBringNoPlace)
	}
	if !wholeWorkspace {
		// Asked before anything is copied; the import asks again.
		if err := authorizeWorkspaceImportArchivePlace(r.app, bringing.By, workspaceID, place); err != nil {
			return bringin.Turn{}, broughtPagesPlaceRefusal(err)
		}
	}
	state := broughtPagesState{}
	if len(bringing.State) > 0 && json.Unmarshal(bringing.State, &state) != nil {
		return bringin.Turn{}, errors.New("where the pages' import was isn't read")
	}
	size, state, err := r.copyBroughtPages(bringing, jobID, state)
	if err != nil {
		return bringin.Turn{}, err
	}
	if state.Copied < size {
		return broughtPagesNext(state, bringin.Turn{}), nil
	}
	upload := workspaceImportArchiveUpload{StorageKey: jobID + ".leafen.zip", SHA256: state.Hash, Bytes: size}
	admission := workspaceArchiveAdmission{
		OwnerID: bringing.By, RequestID: "bring-in:" + jobID, JobID: jobID, Upload: upload,
		Gate: broughtGateShared, BringIn: bringing.ID, Part: bringing.Part.N, Roles: bringing.People, Take: bringing.Take,
	}
	if wholeWorkspace {
		if workspaceID, err = r.workspaceForBroughtPages(bringing, jobID); err != nil {
			return bringin.Turn{}, err
		}
	} else {
		admission.Place = &place
	}
	admission.WorkspaceID = workspaceID
	authorization, err := authorizeWorkspace(r.app, bringing.By, workspaceID, permissionWorkspaceWrite)
	if err != nil {
		return bringin.Turn{}, broughtPagesPlaceRefusal(err)
	}
	if admission.Scanner, err = newOrganizationDLPContentScanner(r.app, authorization.Organization.OrganizationID); err != nil {
		return bringin.Turn{}, err
	}
	if _, _, err := r.startWorkspaceArchiveImportOf(r.app, admission); err != nil {
		return bringin.Turn{}, broughtPagesPlaceRefusal(err)
	}
	r.notify()
	return broughtPagesNext(state, bringin.Turn{Rest: broughtPagesRest}), nil
}

// broughtPagesPlaceRefusal is a refusal of the place as the person reads it: it
// isn't theirs to add to any more, or it is gone. A failure to read is tried
// again.
func broughtPagesPlaceRefusal(err error) error {
	if err == nil || storageFailure(err) {
		return err
	}
	refused := (*refusedForReason)(nil)
	if workspaceImportParentLost(err) || errors.Is(err, errWorkspaceImportArchiveNotFresh) || errors.As(err, &refused) {
		return refuseBroughtPages(errorCodePermissionDenied, meant.PagesBringNoPlace)
	}
	return err
}

// copyBroughtPages writes the next of a part's bytes beside the other imports'
// files, and gives the part's size and how far it is; whole, its hash is the
// file's own.
func (r *durableJobRunner) copyBroughtPages(bringing bringin.Bringing, jobID string, state broughtPagesState) (int64, broughtPagesState, error) {
	directory := filepath.Join(r.app.DataDir(), workspaceImportDirectory)
	whole, partial := filepath.Join(directory, jobID+".leafen.zip"), filepath.Join(directory, "."+jobID+".leafen.zip.coming")
	opened, err := bringing.Open()
	if err != nil {
		return 0, state, err
	}
	defer opened.Close()
	size := opened.Size()
	if state.Copied == size {
		if info, err := os.Stat(whole); err == nil && info.Size() == size {
			return size, state, nil
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-whole")
		}
		// It went with a start that was refused.
		state = broughtPagesState{}
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-directory")
	}
	file, err := os.OpenFile(partial, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-open")
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-size")
	} else if info.Size() < state.Copied {
		state = broughtPagesState{}
	}
	if err := file.Truncate(state.Copied); err != nil {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-from")
	}
	if _, err := file.Seek(state.Copied, io.SeekStart); err != nil {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-from")
	}
	hasher, err := workspaceImportArchivePreparationHasher(state.Hash)
	if err != nil {
		return 0, state, err
	}
	spool := pacedSpoolFrom(file, state.Copied)
	spool.hasher = hasher
	length := min(size-state.Copied, broughtCopyTurnBytes)
	written, err := io.CopyBuffer(spool, io.NewSectionReader(opened, state.Copied, length), make([]byte, workspaceExportReaderWindowBytes))
	if err := errors.Join(err, file.Sync()); err != nil || written != length {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy")
	}
	state.Copied += written
	if state.Hash, err = marshalWorkspaceImportArchiveHash(hasher); err != nil {
		return 0, state, err
	}
	if state.Copied < size {
		return size, state, nil
	}
	state.Hash = hex.EncodeToString(hasher.Sum(nil))
	if err := errors.Join(os.Rename(partial, whole), syncDirectory(directory)); err != nil {
		return 0, state, workspaceImportStorageErrorAt(err, "bring-in-copy-done")
	}
	return size, state, nil
}

// workspaceForBroughtPages makes the workspace a shared one comes into, once.
func (r *durableJobRunner) workspaceForBroughtPages(bringing bringin.Bringing, jobID string) (string, error) {
	user, err := r.app.FindRecordById("users", bringing.By)
	if err != nil {
		return "", err
	}
	name := firstNonempty(meant.OneLine(bringing.Part.Title, maxWorkspaceCreationNameRunes), "Leafen")
	input := workspaceCreateInput{RequestID: "bring-in:" + jobID, Name: name, SkipDefaultPages: true}
	hash, err := workspaceCreationRequestHash(input)
	if err != nil {
		return "", err
	}
	language, err := serverTextLanguage(r.app, bringing.By, nil)
	if err != nil {
		return "", err
	}
	workspaceID := ""
	err = r.app.RunInTransaction(func(txApp core.App) error {
		made, reused, err := createWorkspaceRecords(txApp, user, input, hash, nil, language)
		if err != nil {
			return err
		}
		if reused {
			return errors.New("the workspace for what was shared was asked for with another name")
		}
		workspaceID = made.ID
		return nil
	})
	if errors.Is(err, errWorkspaceCreationRestricted) {
		return "", refuseBroughtPages(errorCodeWorkspaceCreationRestricted, meant.PagesBringNoWorkspace)
	}
	return workspaceID, err
}

// broughtPagesTurn is how a part's import goes.
func (r *durableJobRunner) broughtPagesTurn(bringing bringin.Bringing, job storedJob) (bringin.Turn, error) {
	payload, err := decodeWorkspaceImportPayload(job)
	if err != nil {
		return bringin.Turn{}, err
	}
	switch job.Status {
	case durableJobStatusCompleted:
		brought, err := r.broughtPages(bringing, job, payload)
		return bringin.Turn{End: brought}, err
	case durableJobStatusCanceled:
		return bringin.Turn{}, refuseBroughtPages(errorCodeWorkspaceImportStateInvalid, meant.PagesBringStopped)
	case durableJobStatusFailed:
		return bringin.Turn{}, broughtPagesFailure(job.ErrorCode)
	}
	return broughtPagesNext(broughtPagesState{Copied: bringing.Part.Bytes}, bringin.Turn{Done: job.Processed, Total: job.Total, Rest: broughtPagesRest}), nil
}

// broughtPagesFailure is why a part's import came to nothing, as the person
// reads it.
func broughtPagesFailure(code string) error {
	switch code {
	case errorCodeWorkspaceImportArchiveNewer:
		return refuseBroughtPages(code, meant.PagesBringNewer)
	case errorCodeWorkspaceImportInvalid:
		return refuseBroughtPages(code, meant.PagesBringBroken)
	case errorCodeDLPPolicyBlocked:
		return refuseBroughtPages(code, meant.PagesBringProtected)
	case errorCodePermissionDenied, errorCodePageInTrash, errorCodePageNotFound, errorCodeWorkspaceImportTargetNotFresh:
		return refuseBroughtPages(code, meant.PagesBringNoPlace)
	}
	return errors.New("the import of the pages ended: " + firstNonempty(code, "without saying why"))
}

func (r *durableJobRunner) broughtPages(bringing bringin.Bringing, job storedJob, payload workspaceImportJobPayload) (*bringin.Brought, error) {
	ref := broughtPagesRef{Workspace: job.WorkspaceID, Pages: payload.RootPageIDs, Made: bringing.Part.Kind == bringin.KindWorkspace}
	brought := &bringin.Brought{N: bringing.Part.N, Kind: bringing.Part.Kind, Opens: workspacePath(r.app, job.WorkspaceID, "/"), Ref: broughtJSON(ref)}
	if len(ref.Pages) > 0 && !ref.Made {
		opens, err := pageAddressDestination(r.app, ref.Pages[0])
		if err != nil {
			return nil, err
		}
		if opens != "" {
			brought.Opens = workspacePath(r.app, job.WorkspaceID, opens)
		}
	}
	for _, file := range payload.Risky {
		brought.LeftOut = append(brought.LeftOut, bringin.LeftOut{What: "file", Name: file.Name, Count: 1, Why: broughtRiskyWhy(file.Why)})
	}
	if missing := payload.MissingFiles; missing != nil && missing.Files > len(payload.Risky) {
		brought.LeftOut = append(brought.LeftOut, bringin.LeftOut{What: "files", Count: missing.Files - len(payload.Risky), Why: meant.PagesBringFilesMissing})
	}
	if payload.LeftOut.Count > 0 {
		brought.LeftOut = append(brought.LeftOut, bringin.LeftOut{What: "blocks", Count: payload.LeftOut.Count, Why: meant.PagesBringNotAsItWas})
	}
	return brought, nil
}

func broughtRiskyWhy(why bringin.RiskyKind) meant.Line {
	switch why {
	case bringin.RiskyMacro:
		return meant.PagesBringMacroLeft
	case bringin.RiskyPacked:
		return meant.PagesBringPackedLeft
	}
	return meant.PagesBringProgramLeft
}

// undoBroughtPages puts away what a part brought in: to the trash, where it
// waits as anything deleted does. One that never came to its end is stopped,
// and takes with it all it made; a workspace made for one that did stays, as
// deleting a workspace can't be taken back.
func (r *durableJobRunner) undoBroughtPages(ctx context.Context, by, id string, brought bringin.Brought, state json.RawMessage) (bringin.Turn, error) {
	ended := func(left ...bringin.LeftOut) bringin.Turn {
		return bringin.Turn{End: &bringin.Brought{N: brought.N, Kind: brought.Kind, Opens: brought.Opens, Ref: brought.Ref, LeftOut: left}}
	}
	ref := broughtPagesRef{}
	if len(brought.Ref) > 0 {
		if err := json.Unmarshal(brought.Ref, &ref); err != nil {
			return bringin.Turn{}, err
		}
	} else {
		over, pages, err := r.stopBroughtPages(by, id, brought)
		if err != nil {
			return bringin.Turn{}, err
		}
		if !over {
			return bringin.Turn{State: broughtJSON(broughtUndoState{}), Rest: broughtPagesRest}, nil
		}
		ref.Pages = pages
	}
	at := broughtUndoState{}
	if len(state) > 0 {
		if err := json.Unmarshal(state, &at); err != nil {
			return bringin.Turn{}, err
		}
	}
	if at.At >= len(ref.Pages) {
		return ended(at.left()...), nil
	}
	title, stays, err := trashBroughtPage(r.app, by, id, ref.Pages[at.At])
	if err != nil {
		return bringin.Turn{}, err
	}
	if stays {
		at.Stays = append(at.Stays, title)
	}
	at.At++
	return bringin.Turn{State: broughtJSON(at), Done: at.At, Total: len(ref.Pages)}, nil
}

type broughtUndoState struct {
	At    int      `json:"at"`
	Stays []string `json:"stays,omitempty"`
}

func (state broughtUndoState) left() []bringin.LeftOut {
	left := []bringin.LeftOut{}
	for _, title := range state.Stays {
		left = append(left, bringin.LeftOut{What: "page", Name: title, Count: 1, Why: meant.PagesBringStays})
	}
	return left
}

// trashBroughtPage moves a page to the trash as the person would, and says
// whether it stays, not being theirs to move any more, and what it is called
// where they may still read it: it may have been renamed since it was closed to
// them. One gone or in the trash already is done with.
func trashBroughtPage(app core.App, by, id, pageID string) (string, bool, error) {
	page, err := app.FindRecordById(pagesCollection, pageID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	title := page.GetString("title")
	if page.GetBool("in_trash") {
		return title, false, nil
	}
	input := normalizePageMetadataInput(pageMetadataInput{
		Title: title, ParentID: page.GetString("parent_id"), InTrash: true,
		MutationID: "bring-in-undo:" + id + ":" + pageID, BaseCursor: page.GetInt("cursor"),
	})
	_, status, err := applyPageMetadata(app, by, pageID, input, pageMetadataRequestHash(pageID, input))
	switch {
	case storageFailure(err):
		return "", false, err
	case err == nil && status == pageMetadataApplied:
		return title, false, nil
	case err == nil && (status == pageMetadataCursorConflict || status == pageMetadataReplacementLocked):
		// Changed since it was read, or being written: it is tried again.
		return "", false, errors.New("an imported page was changing as it was to go to the trash")
	}
	app.Logger().Info("an imported page couldn't go to the trash", "pageId", pageID, "status", status, "error", err)
	if _, readErr := authorizePage(app, by, pageID, permissionWorkspaceRead); storageFailure(readErr) {
		return "", false, readErr
	} else if readErr != nil {
		title = ""
	}
	return title, true, nil
}

// stopBroughtPages stops a part's import, and says whether it is over and the
// pages it had already shown.
func (r *durableJobRunner) stopBroughtPages(by, id string, brought bringin.Brought) (bool, []string, error) {
	jobID := broughtPagesJobID(id, brought.N)
	job, err := loadStoredJob(r.app, jobID, "")
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil, r.dropBroughtCopy(jobID)
	}
	if err != nil {
		return false, nil, err
	}
	payload, err := decodeWorkspaceImportPayload(job)
	if err != nil {
		return false, nil, err
	}
	switch job.Status {
	case durableJobStatusQueued:
		if !payload.CancelRequested && payload.Phase != workspaceImportPhasePublishCleanup {
			_, err = r.app.DB().NewQuery(`UPDATE {{leafen_jobs}}
				SET [[payload_json]] = json_set([[payload_json]], '$.cancelRequested', json('true')), [[not_before]] = {:now}, [[updated]] = {:now}
				WHERE [[id]] = {:id} AND [[status]] = 'queued'`).
				Bind(dbx.Params{"id": job.ID, "now": r.clock.now().UnixMilli()}).Execute()
			r.notify()
		}
		return false, nil, err
	case durableJobStatusCompleted:
		return true, payload.RootPageIDs, nil
	}
	if brought.Kind == bringin.KindWorkspace {
		return true, nil, r.dropBroughtWorkspace(by, job)
	}
	return true, nil, nil
}

// dropBroughtCopy takes away a part's bytes no import was started of.
func (r *durableJobRunner) dropBroughtCopy(jobID string) error {
	for _, key := range []string{jobID + ".leafen.zip", "." + jobID + ".leafen.zip.coming"} {
		if err := os.Remove(filepath.Join(r.app.DataDir(), workspaceImportDirectory, key)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// dropBroughtWorkspace deletes the workspace made for one that never came in,
// as long as nothing is in it.
func (r *durableJobRunner) dropBroughtWorkspace(by string, job storedJob) error {
	empty, err := workspaceImportArchiveTargetFresh(r.app, job.WorkspaceID)
	if err != nil || !empty {
		return err
	}
	workspace, err := r.app.FindRecordById(workspacesCollection, job.WorkspaceID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	admission, err := admitWorkspaceDeletion(r.app, by, job.WorkspaceID, "bring-in-undo:"+job.ID, workspace.GetString("name"))
	if err != nil {
		if storageFailure(err) {
			return err
		}
		// Held, or no longer theirs to delete: it stays, with nothing in it.
		r.app.Logger().Info("an empty workspace of a stopped import stays", "workspaceId", job.WorkspaceID, "error", err)
		return nil
	}
	_, err = advanceWorkspaceDeletion(r.app, admission.Job.ID)
	return err
}
