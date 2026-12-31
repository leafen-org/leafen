package platform

// thingParts are what the manifest says of a thing it asks — an address, an
// action, a table —, each by its path, that the line of the thing stands for:
// the line names or counts the thing, and in an update marks it where any of
// these asks more. One that opens something past its thing has a line of its
// own instead (askedRows), as what people with no account reach has. A part
// added to a manifest's type that is in neither stops the web build
// (scripts/generate-app-asks.mjs), as do its words alone in none (wordParts).
var thingParts = map[string]bool{
	"agent.actions":        true,
	"agent.actions.action": true, "agent.actions.asks": true,
	"schedules.key": true, "schedules.cron": true, "schedules.action": true, "schedules.perPerson": true, "schedules.timeZone": true, "schedules.repeatable": true,
	"pages.blocks.key":     true,
	"pages.slashItems.key": true, "pages.slashItems.action": true, "pages.slashItems.block": true,
	"pages.menuActions.key": true, "pages.menuActions.on": true, "pages.menuActions.action": true,
	"pages.propertyEditors.key": true, "pages.propertyEditors.types": true,
	"drive.open": true, "drive.primaryMimeTypes": true, "drive.secondaryMimeTypes": true, "drive.primaryFileExtensions": true,
	"drive.secondaryFileExtensions": true, "drive.makes": true, "drive.sharedDrives": true,
	"drive.makes.key": true, "drive.makes.mimeType": true, "drive.makes.fileExtension": true,
	"network.relay.url": true, "network.relay.secrets": true, "network.relay.privateNetwork": true, "network.relay.credentials": true,
	"network.relay.oauth":  true,
	"network.sockets.host": true, "network.sockets.port": true, "network.sockets.tls": true, "network.sockets.privateNetwork": true,
	"network.sockets.credentials": true, "network.sockets.login": true,
	"network.oauth.key": true, "network.oauth.authorizeUrl": true, "network.oauth.tokenUrl": true, "network.oauth.scopes": true,
	"network.oauth.owner": true, "network.oauth.authorizeParams": true,
	"network.oauth.client.id": true, "network.oauth.client.publicSecret": true, "network.oauth.client.loopback": true,
	"network.direct.url": true, "network.direct.kinds": true,
	"network.mail.to": true, "network.hooks.key": true, "network.hooks.max": true,
	"settings.key": true, "settings.type": true, "settings.defaultPort": true, "settings.allow": true,
	"credentials.key": true, "credentials.owner": true, "credentials.fields": true, "credentials.fields.key": true, "credentials.fields.secret": true,
	"webhooks.key": true, "webhooks.action": true, "webhooks.verify": true,
	"endpoints.key": true, "endpoints.action": true, "endpoints.methods": true, "endpoints.public": true, "endpoints.pages": true,
	"endpoints.fileBodies": true, "endpoints.short": true,
	"tables.key": true, "tables.file": true, "tables.locked": true, "tables.hidden": true, "tables.perPerson": true,
	"events.key": true, "events.types": true, "events.action": true, "events.dataSource": true, "events.properties": true, "events.where": true,
	"events.perPerson":      true,
	"events.where.property": true, "events.where.equals": true, "events.where.notEquals": true, "events.where.empty": true,
	"longRunning.action": true,
	"guests.maxPerRoom":  true, "guests.byAddress": true, "guests.files": true,
	"guests.actions.action": true, "guests.actions.byAddress": true, "guests.actions.perMinute": true, "guests.actions.same": true,
	"guests.files.megabytes": true, "guests.files.total": true,
}
