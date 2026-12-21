package app

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const accessRevisionTable = "leafen_access_revision"

// accessRevisionSQL is the access revision now: as kept, and one for each
// place on a company group that ran out and is on its list still
// (company_group_members_now.go). Time writes nothing as a place runs out,
// so an open page went on taking its person's writes until the sweep came to
// the place; now the revision moves in the same moment. The triggers of a
// place that goes or is given again (company_groups_in_use_schema.go) make
// up for what it counted here, so it never comes back to one seen before.
const accessRevisionSQL = `(COALESCE((SELECT [[revision]] FROM {{` + accessRevisionTable + `}} WHERE [[singleton]] = 'access'), 0)
	+ (SELECT COUNT(*) FROM {{leafen_company_group_members}} WHERE [[expires_at]] > 0 AND [[expires_at]] <= ` + sqlNowMilliseconds + `))`

// currentAccessRevision is the access revision now.
func currentAccessRevision(app core.App) (int64, error) {
	var revision int64
	err := app.DB().NewQuery(`SELECT ` + accessRevisionSQL).Row(&revision)
	return revision, err
}
