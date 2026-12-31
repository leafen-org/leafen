//go:build !leafen_noapps

package app

import "slices"

// organizationAppAccessAuditAction is the organization's audit line for a
// change of who may use an app there.
const organizationAppAccessAuditAction = "organization.app_access.update"

// organizationAppAccessAudit is who may use an app in the organization as an
// audit line keeps it: every member, or how many people and groups were
// chosen; none of them is the app turned off there. People are counted, not
// named: a name would outlive its account on the line.
type organizationAppAccessAudit struct {
	Everyone bool `json:"everyone"`
	People   int  `json:"people"`
	Groups   int  `json:"groups"`
}

// organizationAppAccessChange is a change of who may use an app on its audit
// line: whether it is on now, who could use it before ("from") and who can
// now ("to"), and, where those count the same, whether other people or
// groups were chosen ("others").
func organizationAppAccessChange(before, after organizationAppWire) map[string]any {
	from, to := organizationAppAccessOf(before), organizationAppAccessOf(after)
	change := map[string]any{"on": after.On, "from": from, "to": to}
	if from == to && after.On && before.Grant != nil && after.Grant != nil {
		change["others"] = !sameChosen(before.Grant.UserIDs, after.Grant.UserIDs) || !sameChosen(before.Grant.GroupIDs, after.Grant.GroupIDs)
	}
	return change
}

// organizationAppAccessOf reads an app's row: turned off, it is no one's,
// whoever it is on for again; one the organization never chose for is
// everyone's while the install is open by default.
func organizationAppAccessOf(row organizationAppWire) organizationAppAccessAudit {
	if !row.On || row.Grant == nil || row.Grant.Everyone {
		return organizationAppAccessAudit{Everyone: row.On}
	}
	return organizationAppAccessAudit{People: len(row.Grant.UserIDs), Groups: len(row.Grant.GroupIDs)}
}

// sameChosen is whether two choices hold the same ids, in any order.
func sameChosen(left, right []string) bool {
	left, right = slices.Clone(left), slices.Clone(right)
	slices.Sort(left)
	slices.Sort(right)
	return slices.Equal(left, right)
}
