package store

// stepInviteNotes keeps the note an inviter writes to another
// organization's person with a channel's invitation, mailed with it and
// shown where it waits for them.
const stepInviteNotes = `
ALTER TABLE connect_invites ADD COLUMN note TEXT NOT NULL DEFAULT '';
`
