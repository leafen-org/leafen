package store

// audienceQuestions keeps a presentation's audience questions (v3/audience.go),
// as the original's Q&A: each session a presenter opened, by the short code
// its audience asks at, who may ask (anyone with the link, or the
// organization's people), whether it still takes questions and the question
// shown on the slides; each question asked in it, and each vote on one. They
// go with the presentation.
const audienceQuestions = `
CREATE TABLE audience_sessions (
	id           TEXT PRIMARY KEY,
	file_id      TEXT NOT NULL REFERENCES files(id) ON DELETE CASCADE,
	presenter_id TEXT NOT NULL,
	code         TEXT NOT NULL UNIQUE,
	audience     TEXT NOT NULL,
	accepting    INTEGER NOT NULL DEFAULT 1,
	presented_id TEXT NOT NULL DEFAULT '',
	started_time TEXT NOT NULL,
	ended_time   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX audience_sessions_file ON audience_sessions(file_id, started_time);
CREATE TABLE audience_questions (
	id           TEXT PRIMARY KEY,
	session_id   TEXT NOT NULL REFERENCES audience_sessions(id) ON DELETE CASCADE,
	text         TEXT NOT NULL,
	asker_id     TEXT NOT NULL DEFAULT '',
	asker_key    TEXT NOT NULL,
	named        INTEGER NOT NULL DEFAULT 0,
	created_time TEXT NOT NULL
);
CREATE INDEX audience_questions_session ON audience_questions(session_id, created_time);
CREATE TABLE audience_votes (
	question_id TEXT NOT NULL REFERENCES audience_questions(id) ON DELETE CASCADE,
	voter       TEXT NOT NULL,
	value       INTEGER NOT NULL,
	PRIMARY KEY (question_id, voter)
);
`

// audienceTallies has each question say how many like and dislike it
// (v3/audience_leave.go keeps them with the votes), so that a session's
// answer, which every screen of its audience asks for again every few
// seconds, and the room it has for votes are read off its questions and not
// counted from all their votes.
const audienceTallies = `
ALTER TABLE audience_questions ADD COLUMN likes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE audience_questions ADD COLUMN dislikes INTEGER NOT NULL DEFAULT 0;
UPDATE audience_questions SET
	likes = (SELECT COUNT(*) FROM audience_votes v WHERE v.question_id = audience_questions.id AND v.value > 0),
	dislikes = (SELECT COUNT(*) FROM audience_votes v WHERE v.question_id = audience_questions.id AND v.value < 0);
`
