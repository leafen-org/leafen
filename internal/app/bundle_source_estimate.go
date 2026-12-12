package app

// A bundle's move (notion_bundle_sources.go) reads Leafen, not Notion's API:
// the check against the bundle and the report take seconds, whatever the
// bundle's size. Its time is said as a Notion move's is, by the minute while
// it is short (notionMigrationRoundUp) — a vault of a few notes moves in
// seconds, and "about 5 minutes" for it read as something gone wrong.

// bundleMoveRest is a bundle's check, report and the rest, in minutes: the
// least and the most, as notionMigrationEstimateOf reckons a Notion move's.
var bundleMoveRest = [2]float64{0.1, 0.5}
