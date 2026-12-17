-- Finding requests by their words: each request's title, names and reason
-- in a full-text index of three-letter pieces, so a search of three letters
-- or more reads the requests it finds, not every one. request_rows gives each
-- request a lasting number the index keeps it under.
CREATE TABLE request_rows (
  row INTEGER PRIMARY KEY,
  request TEXT NOT NULL UNIQUE
);
CREATE VIRTUAL TABLE request_words USING fts5(title, requester_name, approver_name, reason, tokenize = 'trigram');
INSERT INTO request_rows (request) SELECT id FROM requests;
INSERT INTO request_words (rowid, title, requester_name, approver_name, reason)
  SELECT request_rows.row, title, requester_name, approver_name, reason FROM requests JOIN request_rows ON request_rows.request = requests.id;
CREATE TRIGGER request_words_added AFTER INSERT ON requests BEGIN
  INSERT INTO request_rows (request) VALUES (NEW.id);
  INSERT INTO request_words (rowid, title, requester_name, approver_name, reason)
    VALUES ((SELECT row FROM request_rows WHERE request = NEW.id), NEW.title, NEW.requester_name, NEW.approver_name, NEW.reason);
END;
CREATE TRIGGER request_words_changed AFTER UPDATE OF title, requester_name, approver_name, reason ON requests
WHEN NEW.title IS NOT OLD.title OR NEW.requester_name IS NOT OLD.requester_name OR NEW.approver_name IS NOT OLD.approver_name OR NEW.reason IS NOT OLD.reason
BEGIN
  DELETE FROM request_words WHERE rowid = (SELECT row FROM request_rows WHERE request = OLD.id);
  INSERT INTO request_words (rowid, title, requester_name, approver_name, reason)
    VALUES ((SELECT row FROM request_rows WHERE request = OLD.id), NEW.title, NEW.requester_name, NEW.approver_name, NEW.reason);
END;
CREATE TRIGGER request_words_gone AFTER DELETE ON requests BEGIN
  DELETE FROM request_words WHERE rowid = (SELECT row FROM request_rows WHERE request = OLD.id);
  DELETE FROM request_rows WHERE request = OLD.id;
END;
