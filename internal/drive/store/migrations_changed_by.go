package store

// changedByWhom finds the changes to files' content and their renames by who
// made them and when: of what a person may take back across the drive
// (v3/rewind.go), what they changed in others' files and shared drives' is
// found so, as what changed in their own is from their files (replacedFiles,
// renamedFiles).
const changedByWhom = `
CREATE INDEX revisions_replacing_by ON revisions(last_modifying_user_id, received_time) WHERE replaces = 1;
CREATE INDEX activities_renames_by ON activities(actor_id, time) WHERE action = 'rename';
`
