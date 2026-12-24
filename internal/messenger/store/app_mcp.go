package store

// stepMCPSwitchedOn has the apps whose people's tokens could use the
// messenger's MCP server while its switch did nothing go on using it, now that
// it does: they are shown switched on, as they were, and are switched off as
// any. An app nobody signed in to stays off, as a new one is.
const stepMCPSwitchedOn = `
UPDATE apps SET manifest = json_set(manifest, '$.settings.is_mcp_enabled', json('true'))
WHERE deleted_at IS NULL AND json_valid(manifest) AND ifnull(json_extract(manifest, '$.settings.is_mcp_enabled'), 0) != 1
	AND id IN (SELECT app FROM tokens WHERE kind = 'user' AND revoked_at IS NULL AND app IS NOT NULL);
`

// countedSteps are the steps whose count of what they changed the server's
// log tells, by what it is a count of.
var countedSteps = map[int]string{
	159: "apps switched on for the messenger's MCP server, as people's tokens of them already used it",
	160: "direct messages given back whom they were with, their invitation revoked",
	173: "places in channels put aside, of people taken out of the channels' workspaces",
}
