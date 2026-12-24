// What someone is called: their full name says who they are, and heads their
// profile and the card over their name; the name they go by — their display
// name, where they gave one — is what they are called by everywhere else, and
// what the letters of a picture not put up yet are of.
// Whether they have an account in use says what can be done with them.
import type { User } from "./usePeople";

/** Someone's full name; for one without, what they go by. */
export const fullName = (user: User): string => user.profile?.real_name || user.real_name || user.name || user.id;

/** What someone goes by: their display name, or their full one. */
export const calledName = (user: User): string => user.profile?.display_name || fullName(user);

/** Whether someone has an account in use: a person who came, and hasn't left —
 * they can be called, told to others and hidden. */
export const inUse = (user: User | undefined): boolean => !user?.is_bot && !user?.deleted && !user?.is_invited_user;
