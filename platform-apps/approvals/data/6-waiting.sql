-- Whom a person's waiting requests wait for, read each morning by what waits
-- alone, whatever they sent before.
CREATE INDEX requests_waiting_of_requester ON requests (requester, workspace, approver) WHERE status = 'waiting';
