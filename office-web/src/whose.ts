// Whose what an editor holds is: the person's who opened the file, whoever signs in here since. Two accounts share a
// browser, and one may sign in, or be changed to, while another's editor still has something the drive hasn't taken
// (App.tsx keeps it open). What it has is kept on this device as its person's, and goes to the drive, as the file's next
// version or in a copy, only while they are the one signed in: sent as whoever was, it was another's words under their
// name, in a file or a drive of theirs. Till then it waits for its person.
import { loadSession } from "@leafen/shared-web/authSessionStore";

/** Whether the person is the one signed in here now, so that what is sent is sent as theirs. */
export const signedInAs = (user: string): boolean => Boolean(user) && loadSession()?.user.id === user;
