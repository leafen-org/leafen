package store

// alertsDeleted keeps an alert deleted from the alert center until its
// thirty days are up, to be brought back in them.
const alertsDeleted = `
ALTER TABLE protection_alerts ADD COLUMN deleted_time TEXT;
CREATE INDEX protection_alerts_deleted ON protection_alerts(deleted_time) WHERE deleted_time IS NOT NULL;
`
