package app

// What a line may say, and whose word each field is taken at. A line says more
// than what it holds: who made it, who confirmed it, that it came from
// elsewhere before. Whoever writes a file writes those too, so each field an
// archive's line has is named here once, by how far it is believed, and one
// that isn't is said by nobody: what a later version adds neither goes in what
// is shared nor comes in by a file, until someone writes here that it does.
// The reader of the lines holds them to it before anything else sees them
// (broughtGate.hears), and what is written for others is held to it too
// (takenLines.settled).

// saidBy is whose word a field of a line is taken at.
type saidBy int

const (
	// saidShared is what a page is and holds. It goes in what people share, and comes in by it.
	saidShared saidBy = iota + 1
	// saidAlike comes in as well, and goes in nothing: another way a tool writes the same.
	saidAlike
	// saidArchived is of a workspace's own, which its archive says and what is
	// shared doesn't: who made something and who changed it, who reacted, what was
	// said and what was deleted. Those it names are names here, and nobody's account.
	saidArchived
	// saidHere is what this server alone can know: who found a page right here, and
	// what came from elsewhere. An archive it sealed and a move bring that, and no
	// file from elsewhere (archiveMadeHere).
	saidHere
	// saidReading is where the reader of the lines left something it read
	// (readWorkspaceImportArchiveYgoLine). No file says it.
	saidReading
)

var (
	saidWriters = saidAs(saidArchived, "createdBy", "lastEditedBy", "keptCreatedBy", "keptLastEditedBy")
	// saidOnAny is on a line of any kind: the people it names first, and what of it stood shut where it was made.
	saidOnAny = saidAs(saidArchived, workspaceArchiveKeptPeopleKey, heldFieldsKey)
)

// saidFields are the fields of each kind of line an archive has.
var saidFields = map[string]map[string]saidBy{
	workspaceExportItemPage: saidOf(saidOnAny, saidWriters,
		saidAs(saidShared, "id", "workspaceId", "teamspaceId", "title", "titleSpans", "parentId", "position", "isLocked", "archivedAt", "icon", "iconType", "cover",
			"coverPosition", "font", "smallText", "fullWidth", "backlinksDisplay", "pageCommentsDisplay", "tableOfContentsDisplay", "inlineCommentsDisplay",
			"kind", "createdAt", "updatedAt", "customEmoji", "anchorBlockId", "anchorLost", "anchorUnmentioned"),
		saidAs(saidAlike, "content", "bodyPosition"),
		saidAs(saidArchived, "privateOwnerId", "reactions", "movedDatabase", "inTrash", "trashedAt"),
		saidAs(saidHere, "verification", "broughtIn")),
	workspaceExportItemBlock: saidOf(saidOnAny, saidWriters,
		saidAs(saidShared, "id", "pageId", "parentId", "position", "type", "content", "text", "createdAt", "updatedAt"),
		saidAs(saidAlike, "legacyText", "bodyPosition")),
	workspaceExportItemDataSource: saidOf(saidOnAny,
		saidAs(saidShared, "id", "pageId", "title", "titleSpans", "description", "descriptionSpans", "descriptionHidden", "icon", "iconType",
			"cover", "coverPosition", "wiki", "wikiOwnerPropertyId", "wikiVerificationPropertyId", "taskFeatures", "dependencyBinding", "starterIdentity",
			"pageLayout", "sprints", "createdAt", "updatedAt", "customEmoji"),
		saidAs(saidArchived, "deletedDatabase"),
		saidAs(saidHere, "verification")),
	workspaceExportItemView: saidOf(saidOnAny,
		saidAs(saidShared, "id", "pageId", "dataSourceId", "containerId", "type", "name", "position", "config")),
	workspaceExportItemProperty: saidOf(saidOnAny,
		saidAs(saidShared, "id", "pageId", "dataSourceId", "type", "name", "position", "config"),
		saidAs(saidArchived, "deletedAt", "undone")),
	workspaceExportItemRow: saidOf(saidOnAny, saidWriters,
		saidAs(saidShared, "id", "pageId", "dataSourceId", "subitemParentId", "position", "values", "createdAt", "updatedAt", "icon", "iconType",
			"cover", "coverPosition", "font", "smallText", "fullWidth", "tableOfContentsDisplay", "inlineCommentsDisplay", "isLocked", "archivedAt", "customEmoji"),
		saidAs(saidArchived, "reactions", "trashedAt", "trashRootId"),
		saidAs(saidHere, "verification", "broughtIn")),
	workspaceExportItemRowPageBlock: saidOf(saidOnAny, saidWriters,
		saidAs(saidShared, "id", "pageId", "rowId", "parentId", "position", "type", "content", "createdAt", "updatedAt"),
		saidAs(saidAlike, "text")),
	workspaceExportItemTemplate: saidOf(saidOnAny,
		saidAs(saidShared, "id", "pageId", "dataSourceId", "position", "title", "name", "icon", "iconType", "cover", "coverPosition", "font",
			"smallText", "fullWidth", "tableOfContentsDisplay", "inlineCommentsDisplay", "properties", "propertySpans", "blocks", "isDefault", "repeat",
			"createdAt", "updatedAt", "customEmoji"),
		saidAs(saidArchived, "deletedAt", "deletedBy")),
	workspaceExportItemDatabaseContainer: saidOf(saidOnAny,
		saidAs(saidShared, "id", "pageId", "blockId", "createdAt", "updatedAt", "parentBlockId", "position", "kind",
			"sourceContainerId", "dataSourceIds", "viewIds")),
	workspaceExportItemCustomEmoji: saidOf(saidOnAny, saidAs(saidShared, "id", "name", "fileId", "createdAt", "updatedAt", "carried")),
	workspaceExportItemTeamspace: saidOf(saidOnAny,
		saidAs(saidShared, "id", "name", "icon", "description", "access", "memberPageRole", "openPageRole", "outsideAccess",
			"disablePublishing", "disableGuests", "disableExport", "membersCanInvite", "membersCanEditSidebar", "archived"),
		saidAs(saidArchived, "archivedOpen")),
	workspaceExportItemDatabaseAutomation: saidOf(saidOnAny,
		saidAs(saidShared, "id", "pageId", "dataSourceId", "name", "scopeType", "viewId", "triggerType", "trigger", "actionDocument",
			"status", "createdAt", "updatedAt"),
		saidAs(saidArchived, "pausedReason")),
	workspaceExportItemComment: saidOf(saidOnAny,
		saidAs(saidArchived, "id", "pageId", "targetKind", "targetId", "blockId", "parentId", "body", "resolved", "createdAt", "editedAt", "reactions",
			"threadState", "author", "authorId", "keptAuthorId")),
	workspaceExportItemBlockTrash: saidOf(saidOnAny,
		saidAs(saidArchived, "rootBlockId", "pageId", "parentId", "predecessorId", "successorId", "snapshot", "blockCount", "deletedAt", "expiresAt")),
	workspaceExportItemRowBlockTrash: saidOf(saidOnAny,
		saidAs(saidArchived, "rootBlockId", "pageId", "rowId", "parentId", "predecessorId", "successorId", "snapshot", "blockCount", "deletedAt", "expiresAt")),
	workspaceExportItemYgo: saidOf(saidOnAny,
		saidAs(saidArchived, "pageId", "formatVersion", "stateHex", "structuralStateHex"),
		saidAs(saidReading, "stateAt", "structuralStateAt")),
}

func saidAs(by saidBy, fields ...string) map[string]saidBy {
	said := make(map[string]saidBy, len(fields))
	for _, field := range fields {
		said[field] = by
	}
	return said
}

func saidOf(several ...map[string]saidBy) map[string]saidBy {
	all := map[string]saidBy{}
	for _, said := range several {
		for field, by := range said {
			all[field] = by
		}
	}
	return all
}
