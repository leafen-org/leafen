-- The rules of a request, held by the file itself.

-- One begins as its requester's draft and nothing else, and takes no other's
-- place: INSERT OR REPLACE would delete that one past the triggers below.
CREATE TRIGGER requests_begin BEFORE INSERT ON requests
WHEN NEW.status <> 'draft' OR NEW.round <> 0 OR NEW.requester = '' OR
  EXISTS (SELECT 1 FROM requests WHERE id = NEW.id OR old_id = NEW.old_id OR rowid = NEW.rowid)
BEGIN SELECT RAISE(ABORT, 'a request begins as a draft'); END;

-- Whose it is never changes.
CREATE TRIGGER requests_keep_requester BEFORE UPDATE ON requests
WHEN NEW.id <> OLD.id OR NEW.requester <> OLD.requester OR NEW.created_at <> OLD.created_at OR NEW.old_id IS NOT OLD.old_id
BEGIN SELECT RAISE(ABORT, 'a request stays its requester''s'); END;

-- A decided one never changes again.
CREATE TRIGGER requests_decided BEFORE UPDATE ON requests
WHEN OLD.status IN ('approved', 'rejected')
BEGIN SELECT RAISE(ABORT, 'it was already decided'); END;

-- The steps there are: a draft or a withdrawn one is sent, a waiting one is decided or withdrawn.
CREATE TRIGGER requests_steps BEFORE UPDATE ON requests
WHEN OLD.status IN ('draft', 'withdrawn', 'waiting') AND NOT (
  OLD.status = 'draft' AND NEW.status IN ('draft', 'waiting') OR
  OLD.status = 'withdrawn' AND NEW.status = 'waiting' OR
  OLD.status = 'waiting' AND NEW.status IN ('approved', 'rejected', 'withdrawn'))
BEGIN SELECT RAISE(ABORT, 'it was already sent'); END;

-- Its requester alone sends it, to someone else, with a title.
CREATE TRIGGER requests_sent BEFORE UPDATE ON requests
WHEN OLD.status IN ('draft', 'withdrawn') AND NEW.status = 'waiting' AND (
  NEW.acted_by <> OLD.requester OR NEW.approver = '' OR NEW.approver = OLD.requester OR trim(NEW.title) = '' OR
  NEW.round <> OLD.round + 1 OR NEW.acted_at = '')
BEGIN SELECT RAISE(ABORT, 'only your own draft can be sent'); END;

-- A waiting one is decided by its approver alone, withdrawn by its requester alone, as it was sent.
CREATE TRIGGER requests_decide BEFORE UPDATE ON requests
WHEN OLD.status = 'waiting' AND NEW.status IN ('approved', 'rejected') AND (NEW.acted_by <> OLD.approver OR NEW.acted_at = '')
BEGIN SELECT RAISE(ABORT, 'only its approver decides it'); END;

CREATE TRIGGER requests_withdraw BEFORE UPDATE ON requests
WHEN OLD.status = 'waiting' AND NEW.status = 'withdrawn' AND (NEW.acted_by <> OLD.requester OR NEW.acted_at = '')
BEGIN SELECT RAISE(ABORT, 'only its requester withdraws it'); END;

CREATE TRIGGER requests_as_sent BEFORE UPDATE ON requests
WHEN OLD.status = 'waiting' AND (NEW.title <> OLD.title OR NEW.approver <> OLD.approver OR NEW.approver_name <> OLD.approver_name OR
  NEW.amount <> OLD.amount OR NEW.currency <> OLD.currency OR NEW.reason <> OLD.reason OR NEW.page <> OLD.page OR
  NEW.workspace <> OLD.workspace OR NEW.round <> OLD.round OR NEW.sent_at <> OLD.sent_at)
BEGIN SELECT RAISE(ABORT, 'a request stays as it was sent'); END;

-- One that was ever sent is kept.
CREATE TRIGGER requests_kept BEFORE DELETE ON requests
WHEN OLD.status <> 'draft'
BEGIN SELECT RAISE(ABORT, 'only your own draft can be deleted'); END;

-- Each step writes its line of the history, with the step itself.
CREATE TRIGGER requests_history AFTER UPDATE ON requests
WHEN NEW.status <> OLD.status
BEGIN
  INSERT INTO events (request, round, what, by, by_name, at, title, approver, approver_name, amount, currency, reason, note)
  VALUES (NEW.id, NEW.round, CASE NEW.status WHEN 'waiting' THEN 'sent' ELSE NEW.status END, NEW.acted_by, NEW.acted_name, NEW.acted_at,
    NEW.title, NEW.approver, NEW.approver_name, NEW.amount, NEW.currency, NEW.reason, NEW.note);
END;

-- The history holds what was done and nothing else, each step once, and never changes.
CREATE TRIGGER events_true BEFORE INSERT ON events
WHEN EXISTS (SELECT 1 FROM events WHERE id = NEW.id OR request = NEW.request AND round = NEW.round AND what = NEW.what) OR
  NOT EXISTS (SELECT 1 FROM requests WHERE id = NEW.request AND round = NEW.round AND acted_by = NEW.by AND acted_name = NEW.by_name AND
    acted_at = NEW.at AND note = NEW.note AND title = NEW.title AND approver = NEW.approver AND approver_name = NEW.approver_name AND
    amount = NEW.amount AND currency = NEW.currency AND reason = NEW.reason AND
    status = CASE NEW.what WHEN 'sent' THEN 'waiting' ELSE NEW.what END)
BEGIN SELECT RAISE(ABORT, 'the history holds only what was done'); END;

CREATE TRIGGER events_unchanged BEFORE UPDATE ON events
BEGIN SELECT RAISE(ABORT, 'the history is kept as it is'); END;

CREATE TRIGGER events_kept BEFORE DELETE ON events
BEGIN SELECT RAISE(ABORT, 'the history is kept as it is'); END;
