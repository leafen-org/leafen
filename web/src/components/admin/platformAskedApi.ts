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
  /** Where that login's tokens are given, the ID of the registration the app carries for it, and the names of the installed apps that carry the same one. */
  trades?: string; client?: string; same?: string[];
  /** Whom a table or a set time is for: "hidden" from all but the app, "locked" to people, or "perPerson". */
  note?: string;
  /** How a connection goes: "tls" or "https", encrypted, or "tcp". */
  over?: string;
  /** What the administrator may let it do at each address of a list they keep: "read", "send", "port". */
  may?: string[];
  /** What a screen loads from an address itself, and what a login asks of the outside account. */
  kinds?: string[]; scopes?: string[];
  /** Guests come by the app's own address too, or mail goes to any. */
  address?: boolean;
};

/**
 * A box of the review (internal/platform/asked_boxes.go): a part of the app
 * the administrator opens or leaves closed by itself, by the part's name, or
 * "links" for the other apps named. An access one, of an app Leafen's list
 * didn't review, starts ticked where the app has no way out of the server and
 * empty where it has one; a wide one, a way out that reaches anyone, starts
 * empty; a spare one, which the app goes without, ticked.
 */
export type PlatformAskedBox = { door: string; kind: "access" | "wide" | "spare"; ticked: boolean; lines: PlatformAskedLine[]; apps?: string[]; sends?: boolean };
/** A part the app asks for that wouldn't work on this server now: "not_here" for one this Leafen doesn't do, "not_set" for one the server isn't set up for, "not_approved" while every app's ways out are shut. */
export type PlatformUnready = { door: string; why: string; lines: PlatformAskedLine[] };

/** What the administrator is to give an app once it is installed, by name, and the parts of it that go without it. */
export type PlatformToGive = { name: string; doors: string[] };

/** Who may use an app: every account but guests, them too, or the people and the company groups chosen; nobody says none of those is left. */
export type PlatformWho = { of: "everyone" | "guests" | "some"; groups?: string[]; people?: PlatformPerson[]; nobody?: boolean };

/**
 * A part of an installed app the administrator opens by itself: its name and
 * the lines that tell of it; closed where they said to keep it off, open for
 * what they may close again, else off and waiting for them.
 */
export type PlatformDoor = { door: string; closed?: boolean; open?: boolean; lines?: PlatformAskedLine[];
  /** How many people opening it asks again (platformAsksAgain.ts). */
  asksAgain?: number };

/** An account of the server's, as who may use an app is chosen from. */
export type PlatformPerson = { userId: string; name: string; email: string };

/** What installing an app does to the drive it uses (internal/platform/drive_comes.go): turned on with it, or kept off by the server's settings; "" where it is on or not used. */
export type PlatformDriveFor = "" | "turnsOn" | "setOff";

/** What an install answers: the app's slug and version, and what came of the drive that was to come on with it, with why where it stays off. */
export type PlatformInstalled = { slug?: string; version?: string; drive?: "on" | "coming" | "off"; driveCause?: string };
