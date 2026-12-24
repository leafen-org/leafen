import type { PlatformDoes } from "./platformAppsApi";
import type { PlatformAskedHead, PlatformAskedKind } from "./platformAsks.generated";

/**
 * What a package asks, a line of the review's list for each kind of it, in
 * the order the server gives them (internal/platform/asked.go): the question
 * an administrator's agent puts to them says the same lines. head is what it
 * is told under.
 */
export type PlatformAskedLine = { kind: PlatformAskedKind; head?: PlatformAskedHead; items: PlatformAskedItem[];
  /** The line in the server's own words, for a kind newer than this screen. */
  said?: string[] };
/** One thing a line tells of; change is what an update makes of it: "new", or open before and asking more now. */
export type PlatformAskedItem = {
  key: string; name?: string; change?: "new" | "more";
  /** It isn't opened by the install alone: closed before by the administrator, or opened by a box of the review; "off", of an app installed, isn't open now. */
  stands?: "shut" | "boxed" | "off";
  /** The number the line is about, and what this server gives of it. */
  count?: number; given?: number;
  /** How far it goes; of an app's files, "managers" where only those who manage the app see them all. */
  does?: PlatformDoes | "managers";
  /** An address: on the private network; the administrator's secrets and people's accounts that go there; the setting it is given in. */
  private?: boolean; secrets?: string[]; carries?: string[]; setting?: string;
  /** A server that sends mail on, to anyone. */
  mails?: boolean;
  /** Where people log in to an outside account, and that the login is the app's own. */
  host?: string; forApp?: boolean;
  /** Whom a table or a set time is for: "hidden" from all but the app, "locked" to people, or "perPerson". */
  note?: string;
  /** How a connection goes: "tls" or "https", encrypted, or "tcp". */
  over?: string;
  /** What a screen loads from an address itself, and what a login asks of the outside account. */
  kinds?: string[]; scopes?: string[];
  /** Guests come by the app's own address too, or mail goes to any. */
  address?: boolean;
};

/**
 * A box of the review (internal/platform/asked_boxes.go): a part of the app
 * the administrator opens or leaves closed by itself, by the part's name, or
 * "links" for the other apps named. A wide one, a way out that reaches
 * anyone, starts empty; a spare one, which the app goes without, ticked.
 */
export type PlatformAskedBox = { door: string; kind: "wide" | "spare"; ticked: boolean; lines: PlatformAskedLine[]; apps?: string[] };
/** A part the app asks for that wouldn't work on this server now: "not_here" for one this Leafen doesn't do, "not_set" for one the server isn't set up for, "not_approved" while every app's ways out are shut. */
export type PlatformUnready = { door: string; why: string; lines: PlatformAskedLine[] };

/** What the administrator is to give an app once it is installed, by name, and the parts of it that go without it. */
export type PlatformToGive = { name: string; doors: string[] };

/** Who may use an app: every account but guests, them too, or the people and the company groups chosen; nobody says none of those is left. */
export type PlatformWho = { of: "everyone" | "guests" | "some"; groups?: string[]; people?: PlatformPerson[]; nobody?: boolean };

/**
 * A part of an installed app the administrator opens by itself: its name and
 * the lines that tell of it; closed where they said to keep it off, open for a
 * way out that reaches anyone they opened, else off and waiting for them.
 */
export type PlatformDoor = { door: string; closed?: boolean; open?: boolean; lines?: PlatformAskedLine[] };

/** An account of the server's, as who may use an app is chosen from. */
export type PlatformPerson = { userId: string; name: string; email: string };
