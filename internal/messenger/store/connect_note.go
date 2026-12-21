package store

// stepInviteNotes keeps the note an inviter writes to another
// organization's person with a channel's invitation, mailed with it and
// shown where it waits for them.
const stepInviteNotes = `
ALTER TABLE connect_invites ADD COLUMN note TEXT NOT NULL DEFAULT '';
`

// stepInvitees keeps whom an invitation made by name is for — someone of an
// organization already connected —, so one that waits on the administrators
// is sent to them once approved.
const stepInvitees = `
ALTER TABLE connect_invites ADD COLUMN invitee INTEGER REFERENCES users(pk);
`
