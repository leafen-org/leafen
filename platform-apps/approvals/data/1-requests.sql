-- A request for approval: what is asked, of whom, and where it stands. The
-- app's worker alone writes it, and the triggers below hold it to the rules
-- whatever the worker does. acted_by and acted_at are who made its last
-- change of status and when; the history (events) is written from them.
CREATE TABLE requests (
  id TEXT PRIMARY KEY,
  old_id TEXT UNIQUE,
  workspace TEXT NOT NULL DEFAULT '',
  workspace_name TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL CHECK (status IN ('draft', 'waiting', 'approved', 'rejected', 'withdrawn')),
  title TEXT NOT NULL DEFAULT '',
  requester TEXT NOT NULL,
  requester_name TEXT NOT NULL DEFAULT '',
  approver TEXT NOT NULL DEFAULT '',
  approver_name TEXT NOT NULL DEFAULT '',
  amount REAL NOT NULL DEFAULT 0 CHECK (amount >= 0),
  currency TEXT NOT NULL DEFAULT '',
  reason TEXT NOT NULL DEFAULT '',
  page TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '',
  round INTEGER NOT NULL DEFAULT 0,
  acted_by TEXT NOT NULL DEFAULT '',
  acted_name TEXT NOT NULL DEFAULT '',
  acted_at TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  sent_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX requests_of_approver ON requests (approver, status, sent_at);
CREATE INDEX requests_of_requester ON requests (requester, created_at);
CREATE INDEX requests_of_workspace ON requests (workspace, sent_at);

-- What was done to a request, by whom and when: kept for good.
CREATE TABLE events (
  id INTEGER PRIMARY KEY,
  request TEXT NOT NULL REFERENCES requests (id),
  round INTEGER NOT NULL,
  what TEXT NOT NULL CHECK (what IN ('sent', 'approved', 'rejected', 'withdrawn')),
  by TEXT NOT NULL,
  by_name TEXT NOT NULL,
  at TEXT NOT NULL,
  title TEXT NOT NULL,
  approver TEXT NOT NULL,
  approver_name TEXT NOT NULL,
  amount REAL NOT NULL,
  currency TEXT NOT NULL,
  reason TEXT NOT NULL,
  note TEXT NOT NULL,
  UNIQUE (request, round, what)
);
