-- The language each person last opened the app in, which their notices are in.
CREATE TABLE people (person TEXT PRIMARY KEY, language TEXT NOT NULL);

-- The waiting requests whose requester was told their approver can't decide them, each time it was sent once.
CREATE TABLE stuck_told (request TEXT NOT NULL, round INTEGER NOT NULL, PRIMARY KEY (request, round));
