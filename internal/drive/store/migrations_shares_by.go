package store

// sharesByWhom finds the shares a person made, the last first: whom they share
// with often leads the people the share dialog lists (v3/people_suggested.go).
const sharesByWhom = `
CREATE INDEX activities_shares_by ON activities(actor_id, time) WHERE action = 'permissionChange';
`
