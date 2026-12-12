package app

import "regexp"

// Leafen's own IDs: what it names its objects by where it gives no UUID — a
// record's 15 lowercase letters and digits (leafenOwnID), or one made from a
// digest, lowercase words then a hyphen and 24 to 64 hexadecimal digits: a
// database template's database, source, views and example rows
// ("starter-<32 hex>", databaseStarterIdentity), a wiki's database, source
// and views ("wiki-<part>-<24 hex>", newWikiDatabaseIDs). The screen's
// addresses carry them (/p/<ID>, ?v=<ID>). One rule for the MCP tools, which
// read one whole in an address (mcpOwnSlugShapedID), and the
// Notion-compatible API, whose bodies and addresses take one wherever they
// take a UUID — an agent that copied a template's database from the address
// bar was refused it as no UUID while the MCP took it; any other shape is
// still refused, as an ID that is no UUID is.
var leafenMadeID = regexp.MustCompile(`^[a-z][a-z0-9]*(?:-[a-z0-9]+)*-[0-9a-f]{24,64}$`)

// leafenOwnObjectID is whether an ID has the shape of Leafen's own.
func leafenOwnObjectID(id string) bool {
	return leafenOwnID.MatchString(id) || leafenMadeID.MatchString(id)
}
