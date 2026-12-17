package app

// The sign-in log. Each line it takes is counted in leafen_sign_in_places by
// a trigger on it (sign_in_places_schema.go): a migration that makes this
// table again, as 968 did, makes that trigger again with its others.
const authAuditEventsTable = "leafen_auth_audit_events"
