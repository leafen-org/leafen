package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// nameVerificationPeople names the owners of verifications, and whoever
// verified them, to their reader as the workspace's people are told
// (workspacePeopleTold): an address only to who reads others', and someone
// who isn't the workspace's by their ID alone. A verification's owners are
// its Owner's value, which holds whatever ID it was given.
func nameVerificationPeople(
	app core.App, readerID, workspaceID string, owners [][]pageVerificationOwner, verifiers []*verifiedPageRef,
) error {
	ids := []string{}
	for _, list := range owners {
		for _, owner := range list {
			ids = append(ids, owner.UserID)
		}
	}
	for _, verifier := range verifiers {
		ids = append(ids, verifier.ID)
	}
	if ids = uniqueStrings(ids); len(ids) == 0 {
		return nil
	}
	people, err := workspacePeopleTold(app, readerID, workspaceID, ids)
	if err != nil {
		return err
	}
	addresses, err := workspacePeopleAddresses(app, readerID, workspaceID, people)
	if err != nil {
		return err
	}
	names := make(map[string]string, len(people))
	for _, person := range people {
		names[person.UserID] = person.DisplayName
	}
	for _, list := range owners {
		for index := range list {
			list[index].Name, list[index].Email = names[list[index].UserID], addresses[list[index].UserID]
		}
	}
	for _, verifier := range verifiers {
		verifier.Name = names[verifier.ID]
	}
	return nil
}
