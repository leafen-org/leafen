package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A run's people step: the plan's people take the Notion people the import
// named, those it invites invited first. A person the workspace doesn't take
// is passed by, not the step: the workspace keeps only so many invitations
// waiting (maxWorkspaceMemberInvitations), and a
// company larger than that moving here had the fourth step of 32 people stop
// for it, with the members and the invited of that step and of every one after
// it left unmatched and only a code in the report. Those passed by keep their
// Notion name, are counted and named apart in the report, and a run again goes
// on from them.

// notionMigrationInviteCancelled is why someone the plan invites wasn't: an
// invitation this move sent them was cancelled since.
const notionMigrationInviteCancelled = "cancelled"

// notionMigrationPeoplePassed is, in a run's payload, whom the plan invites
// and the workspace didn't take, by their Notion ID (canonicalNotionID), each
// with why: errorCodeWorkspaceMemberInvitationsFull, notionMigrationInviteCancelled,
// or the code of the rule that keeps them out.
type notionMigrationPeoplePassed struct {
	PeopleNotInvited map[string]string `json:"peopleNotInvited,omitempty"`
}

// passInvites notes those a people step didn't invite.
func (passed *notionMigrationPeoplePassed) passInvites(people map[string]string) {
	if len(people) > 0 && passed.PeopleNotInvited == nil {
		passed.PeopleNotInvited = make(map[string]string, len(people))
	}
	for id, code := range people {
		passed.PeopleNotInvited[id] = code
	}
}

// notInvitedCounts is how many of them the full invitations kept out, and how
// many a rule of the server's or an organization's did.
func (passed notionMigrationPeoplePassed) notInvitedCounts() (waiting, refused int) {
	for _, code := range passed.PeopleNotInvited {
		switch code {
		case errorCodeWorkspaceMemberInvitationsFull:
			waiting++
		case notionMigrationInviteCancelled:
		default:
			refused++
		}
	}
	return waiting, refused
}

// mapNotionMigrationPeople has the plan's people take the Notion people the
// import named, through the imported people mapping, a turn at a time, and
// reports whether the mapping goes on.
func (r *durableJobRunner) mapNotionMigrationPeople(job storedJob, payload *notionImportJobPayload, step notionMigrationStep) (bool, error) {
	if r.ygo == nil {
		return false, errNotionMigrationRestructure
	}
	requestID := "notion-migration-" + job.ID + "-people-" + step.TargetID
	mappings, err := notionMigrationPeopleStepMappings(r.app, job, requestID, payload, step.People)
	result := notionImportedPeopleApplyResult{}
	if err == nil && len(mappings) > 0 {
		result, err = applyImportedPeopleMappingTurn(r.app, r.ygo, job.Owner, job.WorkspaceID, notionImportedPeopleApplyInput{
			RequestID: requestID, Mappings: mappings, Continuation: payload.PeopleContinuation,
		})
	}
	if err != nil {
		// The mapping covers the workspace's imported pages, not only this
		// run's; what stops it is reported, and it can be done again from
		// the import setting — let go of, so that needn't wait — while what
		// moved stays.
		payload.PeopleContinuation = ""
		if releaseErr := releaseImportedPeopleMappingJob(r.app, job.Owner, requestID); releaseErr != nil {
			return false, releaseErr
		}
		code := errorCodeImportedPeopleMappingFailed
		if isPermissionDenied(err) {
			code = errorCodePermissionDenied
		}
		return false, updateNotionMigrationRunReport(r.app, payload.MigrationID, func(report *notionMigrationRunReport) {
			report.PeopleError = code
		})
	}
	if len(mappings) > 0 && result.Status != "completed" {
		payload.PeopleContinuation = result.Continuation
		return true, nil
	}
	payload.PeopleContinuation = ""
	run, err := loadNotionMigration(r.app, job.Owner, job.WorkspaceID, payload.MigrationID)
	if err != nil {
		return false, err
	}
	// Those it invited are mapped too, to who they become once they join: the
	// report counts them as invited (peopleInvited), not among the members.
	if err := rememberInvitedImportedPeople(r.app, job.WorkspaceID, mappings, run.RunStarted); err != nil {
		return false, err
	}
	invitees := len(importedPeopleInviteesNamed(mappings))
	return false, updateNotionMigrationRunReport(r.app, payload.MigrationID, func(report *notionMigrationRunReport) {
		report.PeopleMapped += max(result.MappedPeople-invitees, 0)
		report.PeopleSkippedPages += result.SkippedPages
		report.PeopleNotInvited, report.PeopleInviteRefused = payload.notInvitedCounts()
	})
}

// notionMigrationPeopleStepMappings is what a people step maps its people to,
// by the ID their values hold: settled once, in the step's first turn, when
// those the plan invites are invited, and read back after it from the mapping
// it began. Asked again each turn, an invitation that found no room would find
// some as others joined meanwhile, and the mapping begun refuses another's
// people.
func notionMigrationPeopleStepMappings(
	app core.App, job storedJob, requestID string, payload *notionImportJobPayload, people map[string]string,
) (map[string]string, error) {
	mappings := make(map[string]string, len(people))
	begun, err := loadImportedPeopleMappingJobByRequest(app, job.Owner, requestID)
	if err == nil {
		return mappings, json.Unmarshal([]byte(begun.MappingsJSON), &mappings)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	ids := make([]string, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	passed := map[string]string{}
	for _, id := range ids {
		target := people[id]
		if email, invite := strings.CutPrefix(target, notionMigrationInvitePrefix); invite {
			invited, refusal, err := inviteNotionMigrationPerson(app, job, payload.MigrationID, email)
			if err != nil {
				return nil, err
			}
			if refusal != "" {
				passed[id] = refusal
				continue
			}
			target = invited
		}
		mappings[notionMigrationKeptID(id)] = target
	}
	payload.passInvites(passed)
	return mappings, nil
}

// inviteNotionMigrationPerson brings a person the plan invites into the
// workspace by their address, as its owner adding the address does
// (admitWorkspaceMember) — approving the plan is the invite's press, as
// choosing someone in a share invites them —, and answers who their values
// name: the member whose address it is, who joined since an earlier run or had
// an account here, or an invitee, who becomes their account once it proves
// the address (people_value_invitee_runner.go). Someone the workspace doesn't
// take is answered with why instead, as is someone whose invitation from this
// move was cancelled since: cancelled to make room, they would take it again
// before those left.
func inviteNotionMigrationPerson(app core.App, job storedJob, migrationID, email string) (target, refusal string, err error) {
	if member, err := notionMigrationMemberAt(app, job.WorkspaceID, email); err != nil || member != "" {
		return member, "", err
	}
	if cancelled, err := notionMigrationInviteCancelledSince(app, job.WorkspaceID, migrationID, email); err != nil {
		return "", "", err
	} else if cancelled {
		return "", notionMigrationInviteCancelled, nil
	}
	_, err = admitWorkspaceMember(app, workspaceMemberAdmissionRequest{
		ActorID: job.Owner, WorkspaceID: job.WorkspaceID, Email: email, ResolveByEmail: true, Request: context.Background(),
	})
	if code := workspaceMemberAddRefusalCode(err); code != "" {
		return "", code, nil
	}
	if err != nil {
		return "", "", err
	}
	if member, err := notionMigrationMemberAt(app, job.WorkspaceID, email); err != nil || member != "" {
		return member, "", err
	}
	if err := registerOfferedPeopleValueInvitees(app, job.WorkspaceID, job.Owner, []string{email}); err != nil {
		return "", "", err
	}
	return peopleValueInviteeID(job.WorkspaceID, email), "", nil
}

// notionMigrationMemberAt is the workspace's member whose address it is, whom
// person values may name, or "" for none.
func notionMigrationMemberAt(app core.App, workspaceID, email string) (string, error) {
	member, err := findWorkspaceMemberByEmail(app, workspaceID, email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	eligible, err := eligibleImportedPeopleTargets(app, workspaceID, []string{member.Id})
	if err != nil || !eligible[member.Id] {
		return "", err
	}
	return member.Id, nil
}

// notionMigrationInviteCancelledSince says whether an address was invited to
// the workspace since the migration was made and that invitation cancelled,
// none waiting for it now.
func notionMigrationInviteCancelledSince(app core.App, workspaceID, migrationID, email string) (bool, error) {
	var cancelled int
	err := app.DB().NewQuery(`
		SELECT EXISTS (SELECT 1 FROM {{leafen_workspace_invitations}} [[invitation]]
				JOIN {{leafen_notion_migrations}} [[migration]] ON [[migration]].[[id]] = {:migration}
				WHERE [[invitation]].[[workspace_id]] = {:workspace} AND [[invitation]].[[email]] = {:email}
					AND [[invitation]].[[status]] = 'cancelled' AND [[invitation]].[[created_at]] >= [[migration]].[[created_at]])
			AND NOT ` + pendingMembershipInvitationSQL("{:workspace}", "{:email}", false) + `
	`).Bind(dbx.Params{"workspace": workspaceID, "migration": migrationID, "email": email}).Row(&cancelled)
	return cancelled != 0, err
}
