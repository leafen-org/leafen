-- What a person sees is read by indexes, whatever the history holds: the
-- requests of one requester or approver in the order they were sent, those
-- an approver ever decided, and how many requests of a workspace stand in
-- each state, kept by the file itself.
CREATE INDEX requests_sent_by_requester ON requests (requester, sent_at, id);
CREATE INDEX requests_sent_to_approver ON requests (approver, sent_at, id);
CREATE INDEX requests_sent_in_workspace ON requests (workspace, sent_at, id);
CREATE INDEX events_of_approver ON events (approver, request);

-- How many sent requests of a workspace stand in each state.
CREATE TABLE request_counts (
  workspace TEXT NOT NULL,
  status TEXT NOT NULL,
  n INTEGER NOT NULL,
  PRIMARY KEY (workspace, status)
) WITHOUT ROWID;

INSERT INTO request_counts (workspace, status, n)
SELECT workspace, status, COUNT(*) FROM requests WHERE status <> 'draft' GROUP BY workspace, status;

CREATE TRIGGER request_counts_moved AFTER UPDATE OF status, workspace ON requests
WHEN OLD.status <> NEW.status OR OLD.workspace <> NEW.workspace
BEGIN
  UPDATE request_counts SET n = n - 1 WHERE OLD.status <> 'draft' AND workspace = OLD.workspace AND status = OLD.status;
  INSERT INTO request_counts (workspace, status, n) SELECT NEW.workspace, NEW.status, 1 WHERE NEW.status <> 'draft'
    ON CONFLICT (workspace, status) DO UPDATE SET n = n + 1;
END;

CREATE TRIGGER request_counts_gone AFTER DELETE ON requests
WHEN OLD.status <> 'draft'
BEGIN
  UPDATE request_counts SET n = n - 1 WHERE workspace = OLD.workspace AND status = OLD.status;
END;
