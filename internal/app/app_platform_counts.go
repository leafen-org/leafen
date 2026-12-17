//go:build !leafen_noapps

package app

// What apps do is counted in memory and saved each minute: their usage
// (app_platform_budget.go), their endpoints' (app_platform_endpoint_quotas.go)
// and what they read of people's data (app_platform_reads.go).

// appCountedHour is an app's hour, as its usage is counted.
type appCountedHour struct {
	installID string
	hour      int64
}

// saveAppCounts saves counts taken out of memory, each by its own write. One
// that isn't saved is put back, to be saved with those that come meanwhile,
// and the others go on — but for a store busy or unavailable, which would
// keep each waiting in turn: they are all put back then. The first failure
// used to lose every count not saved before it.
func saveAppCounts[Key comparable, Count any](counts map[Key]Count, save func(Key, Count) error, putBack func(Key, Count)) error {
	var failed error
	for key, count := range counts {
		if !storePassing(failed) {
			err := save(key, count)
			if err == nil {
				continue
			}
			failed = err
		}
		putBack(key, count)
	}
	return failed
}
