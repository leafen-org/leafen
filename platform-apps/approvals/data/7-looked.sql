-- Where each person's weekday reminder stopped looking for approvers who left
-- a workspace: the next morning goes on from the workspace after it.
CREATE TABLE stuck_looked (person TEXT PRIMARY KEY, workspace TEXT NOT NULL);
