package store

// signatureRequests keeps the electronic signatures asked of PDFs: the
// places a PDF was given for them, each request's own copy with who is asked
// and what they signed with, and what was done when.
const signatureRequests = `
-- Where a PDF is to be signed, kept with it to ask again from: the signers'
-- labels and the fields (v3/signatures.go), as JSON.
CREATE TABLE signature_places (
	file_id  TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	places   TEXT NOT NULL
);

-- A request is of a PDF made for it. source_id is the file it was made from
-- and source_revision the version, revision the content that is signed, over
-- which the signed file is written once all have signed: 'SIGNED' until that
-- is done, then 'COMPLETED'. zone is the requester's minutes from UTC, which
-- the trail's times are told in, title_picture the title as a picture where
-- its letters need one. The next reminder goes out at remind_time, '' for none.
CREATE TABLE signature_requests (
	file_id         TEXT PRIMARY KEY REFERENCES files(id) ON DELETE CASCADE,
	requester_id    TEXT NOT NULL,
	source_id       TEXT NOT NULL DEFAULT '',
	source_revision TEXT NOT NULL DEFAULT '',
	revision        TEXT NOT NULL,
	status          TEXT NOT NULL CHECK (status IN ('PENDING', 'SIGNED', 'COMPLETED', 'DECLINED', 'CANCELED')),
	places          TEXT NOT NULL,
	message         TEXT NOT NULL DEFAULT '',
	language        TEXT NOT NULL DEFAULT '',
	zone            INTEGER NOT NULL DEFAULT 0,
	title_picture   BLOB,
	remind_time     TEXT NOT NULL DEFAULT '',
	reminded        INTEGER NOT NULL DEFAULT 0,
	created_time    TEXT NOT NULL,
	completed_time  TEXT
);
CREATE INDEX signature_requests_requester ON signature_requests(requester_id, status);
CREATE INDEX signature_requests_remind ON signature_requests(remind_time) WHERE remind_time <> '';
CREATE INDEX signature_requests_signed ON signature_requests(file_id) WHERE status = 'SIGNED';

-- A signer is an account, or an address whose person has none yet: the
-- permission is the one that lets them open the file, given to the account
-- they come with. signed is what they signed with, as JSON.
CREATE TABLE signature_signers (
	file_id       TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	position      INTEGER NOT NULL,
	label         TEXT NOT NULL DEFAULT '',
	permission_id TEXT NOT NULL DEFAULT '',
	user_id       TEXT,
	address       TEXT NOT NULL DEFAULT '',
	status        TEXT NOT NULL DEFAULT 'PENDING' CHECK (status IN ('PENDING', 'SIGNED', 'DECLINED')),
	name          TEXT NOT NULL DEFAULT '',
	signed        TEXT NOT NULL DEFAULT '{}',
	signed_time   TEXT,
	PRIMARY KEY (file_id, position)
);
CREATE INDEX signature_signers_user ON signature_signers(user_id, status);
CREATE INDEX signature_signers_permission ON signature_signers(permission_id) WHERE user_id IS NULL;

CREATE TABLE signature_log (
	id      INTEGER PRIMARY KEY,
	file_id TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	time    TEXT NOT NULL,
	user_id TEXT NOT NULL DEFAULT '',
	kind    TEXT NOT NULL CHECK (kind IN ('REQUESTED', 'SIGNED', 'DECLINED', 'CANCELED', 'COMPLETED', 'REMINDED'))
);
CREATE INDEX signature_log_file ON signature_log(file_id, id);
`
