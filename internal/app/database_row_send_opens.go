package app

import (
	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// What a send opens. Someone who reads the item is sent it as anyone who
// opens it is; only one who can't read it at all has to be given it first.
// Two things may let its recipient do more than they could: a share of their
// own, which a sender who may share gives whoever can't answer on it — to
// comment, or to edit an item of something to do (rowSendTaskLike) —, and a
// page-level rule of the property that names them, which gives what it gives
// anyone named there. A share given by hand keeps a rule from widening it, so
// the send gives one only where being named gives less. The window's list and
// the send itself read this one answer.

// rowSendWay is how a send comes. Shares is one from the screen, which gives
// the item to someone it doesn't open to: a key's and an agent's share
// nothing. InApp is one made in the app or by a key on its routes, which a
// locked page keeps out as it does any change of its values there; an agent's
// goes by its access alone, as its other changes do.
type rowSendWay struct{ Shares, InApp bool }

// rowSendOpening is what a send lets its recipient do on the item that they
// can't yet: the role they have by it, none where it changes nothing, and
// whether a share gives it.
type rowSendOpening struct {
	Role  pageAccessRole
	Share bool
}

// rowSendGiving is what a send of an item may give: the role of the share its
// sender gives, none from one who may not share it, and the role a rule of
// each person property gives whoever it names.
type rowSendGiving struct {
	Share pageAccessRole
	Rules map[string]pageAccessRole
}

// readRowSendGiving reads what sending the item gives; mayShare is whether
// its sender shares it with whom they send it to.
func readRowSendGiving(app core.App, item databaseRowPageAuthority, mayShare bool) (rowSendGiving, error) {
	giving := rowSendGiving{Rules: map[string]pageAccessRole{}}
	if mayShare {
		giving.Share = pageAccessRoleComment
		if taskLike, err := rowSendTaskLike(app, item.DataSourceID); err != nil {
			return giving, err
		} else if taskLike {
			giving.Share = pageAccessRoleEdit
		}
	}
	rules, err := loadDatabasePageRulesOfSource(app, item.DataSourceID)
	for _, rule := range rules {
		giving.Rules[rule.PropertyID] = max(giving.Rules[rule.PropertyID], pageAccessRoleFromTeamspaceRole(rule.Role))
	}
	return giving, err
}

// opens is what sending the item to someone who has role on it now lets them
// do besides, named in the property.
func (giving rowSendGiving) opens(app core.App, rowID, personID, propertyID string, role pageAccessRole) (rowSendOpening, error) {
	opening := rowSendOpening{}
	if role < pageAccessRoleComment && giving.Share > role {
		opening = rowSendOpening{Role: giving.Share, Share: true}
	}
	ruled := giving.Rules[propertyID]
	if ruled <= role || ruled < opening.Role {
		return opening, nil
	}
	// A rule gives nothing to someone with a share by hand, nor where it is closed to them (page_rule_closings.go).
	var held bool
	if err := app.DB().NewQuery(`SELECT ` + databasePageSharedByHandSQL + ` OR EXISTS (
			SELECT 1 FROM {{leafen_page_rule_closings}} WHERE [[page_id]]={:pageId} AND [[person_id]]={:principalId})`).
		Bind(dbx.Params{"pageId": rowID, "principalId": personID}).Row(&held); err != nil || held {
		return opening, err
	}
	return rowSendOpening{Role: ruled}, nil
}

// tell writes on a target what the send lets them do besides: by any property,
// and by each whose rule makes it otherwise.
func (giving rowSendGiving) tell(app core.App, rowID string, properties []rowSendPropertyWire, role pageAccessRole, target *rowSendTargetWire) error {
	opening, err := giving.opens(app, rowID, target.UserID, "", role)
	if err != nil {
		return err
	}
	target.Gains = rowSendGain(opening)
	for _, property := range properties {
		if giving.Rules[property.ID] == pageAccessRoleNone {
			continue
		}
		opening, err := giving.opens(app, rowID, target.UserID, property.ID, role)
		if err != nil {
			return err
		}
		if gain := rowSendGain(opening); gain != target.Gains {
			if target.GainsNamedIn == nil {
				target.GainsNamedIn = map[string]string{}
			}
			target.GainsNamedIn[property.ID] = gain
		}
	}
	return nil
}

// rowSendGain is an opening's role as the list and a share name it, "" for none.
func rowSendGain(opening rowSendOpening) string {
	if opening.Role == pageAccessRoleNone {
		return ""
	}
	return pageAccessRoleName(opening.Role)
}

// rowSendTaskUnseen says that the task a send made doesn't open to whom it
// names yet, and the way on, "" where it does: a key's send doesn't share it,
// nor one by someone without full access to it.
func rowSendTaskUnseen(app core.App, actorID, personID, name, taskID string) (string, error) {
	task, err := authorizeDatabaseRowPage(app, actorID, taskID, permissionWorkspaceRead)
	if err != nil {
		if storageFailure(err) {
			return "", err
		}
		return "", nil
	}
	role, err := databaseRowPageAccessRole(app, personID, task)
	if err != nil || role >= pageAccessRoleView {
		return "", err
	}
	sender, err := databaseRowPageAccessRole(app, actorID, task)
	if err != nil {
		return "", err
	}
	if sender < pageAccessRoleFullAccess {
		return name + " can't open the new task yet, and only someone with full access to it can share it: ask for it to be shared with them", nil
	}
	return name + " can't open the new task yet: share it with them — leafen_call POST /pages/" + taskID +
		"/public-mutations with action grant_permission, which asks first", nil
}
