package store

// unsuggested marks an item a person said is no helpful suggestion: Home
// suggests it to them no more, on whatever they use, as the original's does.
const unsuggested = `
ALTER TABLE file_user_state ADD COLUMN unsuggested INTEGER NOT NULL DEFAULT 0;
`
