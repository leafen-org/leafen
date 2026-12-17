package store

// stepOAuthPKCE keeps with a code its PKCE challenge (S256), which its trade
// must answer with the verifier (Slack's oauth.v2.user.access), and the
// nonce Sign in with Slack's id_token says back.
const stepOAuthPKCE = `
ALTER TABLE oauth_grants ADD COLUMN code_challenge TEXT;
ALTER TABLE oauth_grants ADD COLUMN nonce TEXT;
`
