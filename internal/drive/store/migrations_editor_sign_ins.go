package store

// editorSignIns keeps which of a person's sign-ins an editor's token was made
// in, as a channel's (channelSignIns): a token works no longer than the
// sign-in does. One made before has none, and lapses in its own hours.
const editorSignIns = `
ALTER TABLE editor_tokens ADD COLUMN sign_in TEXT NOT NULL DEFAULT '';
`
