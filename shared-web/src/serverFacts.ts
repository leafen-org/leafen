// What this server is, as every window that shares or invites tells it to
// whoever does: whether it sends mail at all — a mail server set, as its
// public settings say — and who can open the links it makes, at the address
// they are made with (linkOrigin). The documents' share window and their
// invitations, and the services' share and invite windows, read both here, so
// one server isn't said to mail in one window and not in another, nor its
// links to open for anyone in one and for this computer alone in the next.
import { useEffect, useState } from "react";
import { addressReach } from "./addressReach";
import { isQuickTunnelAddress } from "./quickTunnelAddress";
import { serverAdminFromHere } from "./serverAdministrator";
import {
  hasPublishedAddress, linkOrigin, publishedAddressFault, readRuntimeConfig, serverOrigin, setPublishedAddress, unreachedIsStartAddress, unreachedPublishedAddress,
} from "./serverOrigin";
import { languageRead, wordsFrom } from "./sharedWords";
import en from "./locales/en/serverFacts.json";

/**
 * Who can open a link made at an address, the one links are made at when
 * none is given: "loopback" the server's computer alone, "home" its network
 * alone, "quick" anyone but only until Leafen starts again (a quick tunnel's,
 * which changes), "unreached" no one (the server's public address, which
 * links are made with, doesn't lead to it), "" anyone.
 */
export type LinkReach = "loopback" | "home" | "quick" | "unreached" | "";

export function linkReach(address?: string): LinkReach {
  const at = address || linkOrigin();
  const gone = unreachedPublishedAddress();
  try {
    if (gone && new URL(at, gone).origin === gone) return "unreached";
  } catch {
    // An address that reads as none is judged by its host below.
  }
  return addressReach(at) || (isQuickTunnelAddress(at) ? "quick" : "");
}

/**
 * Whether the links in the server's mail open for people elsewhere: only at
 * a public address of its own that isn't this computer's — the server writes
 * none at an address only it opens (its othersLinkOrigin).
 */
export function mailLinksOpen(): boolean {
  return hasPublishedAddress() && addressReach(linkOrigin()) !== "loopback";
}

/**
 * What became of the mail an invitation by address asks for, said alike by
 * every place that invites one — the share window's notice and the invitee's
 * row, and "멤버 추가하기": sent with its link; sent without one, as a server
 * with no public address can't make links others open, so the link is the
 * inviter's to hand on; not sent at all, where the server sends no mail;
 * waiting its turn past the limits on invitation mail per inviter and per
 * address, where it does, or not sent past them when too many wait already
 * (invitation_mail_line.go); or failed, every try or the last one.
 */
export type InviteMail = "sent" | "sentWithoutLink" | "notSent" | "waiting" | "limited" | "failed";

/**
 * The mail's fate, from whether the server sends mail (it has read its
 * runtime config) and what the server kept of this invitation's mail, when
 * it didn't go.
 */
export function inviteMail(mailSends: boolean, held: "waiting" | "limited" | "failed" | "" = ""): InviteMail {
  if (!mailSends) return "notSent";
  if (held) return held;
  return mailLinksOpen() ? "sent" : "sentWithoutLink";
}

/** The facts a sharing or inviting window says: whether mail goes, and who opens the links it makes. */
export type ServerFacts = { mailSends: boolean; reach: LinkReach };

// A reading of the public settings this recent serves a window opening.
const FRESH_MS = 30_000;

/**
 * The server's facts, from its public settings (runtime-config) read at most
 * a little while ago — the public address with them, which links are made
 * at; null where they didn't come.
 */
export async function readServerFacts(): Promise<ServerFacts | null> {
  const config = await readRuntimeConfig(FRESH_MS);
  if (!config) return null;
  setPublishedAddress(typeof config.publicAddress === "string" ? config.publicAddress : "", publishedAddressFault(config));
  return { mailSends: config.emailRecoveryAvailable === true, reach: linkReach() };
}

/** The server's facts for a window as it opens, null until read or where they couldn't be. */
export function useServerFacts(): ServerFacts | null {
  const [facts, setFacts] = useState<ServerFacts | null>(null);
  useEffect(() => {
    let live = true;
    void readServerFacts().then((read) => live && setFacts(read));
    return () => {
      live = false;
    };
  }, []);
  return facts;
}

const wordsIn = wordsFrom(import.meta.glob<{ default: Partial<typeof en> }>("./locales/*/serverFacts.json", { eager: true }), en);

/**
 * What a service's sharing or inviting window says, where a link is made to
 * hand on, of who can open it — the documents' share window's words
 * (web/src/components/product/LocalAddressHint.tsx) — and the way to the
 * setting that lets others, for the server's administrator alone to be shown:
 * null where anyone can. "This computer" is said only to someone on the
 * server's computer, by the address the page reaches it at.
 */
export function reachSaid(reach: LinkReach, language?: string): { line: string; fix: string; href: string } | null {
  if (!reach) return null;
  const word = wordsIn(languageRead(language));
  const here = addressReach(serverOrigin()) === "loopback";
  const line = reach === "unreached" ? word(unreachedIsStartAddress() ? "unreached" : "notOpening").replace("{{address}}", unreachedPublishedAddress())
    : reach === "quick" ? word(here ? "quick" : "quickAway")
    : word(reach === "home" ? "homeOnly" : here ? "loopbackOnly" : "loopbackServerOnly");
  const fix = word(reach === "unreached" ? "fixAddress" : reach === "quick" ? "keepAddress" : "turnOn");
  return { line, fix, href: serverAdminFromHere("server-tunnel") };
}

/**
 * What a service's window that would show another device a QR says in its
 * place where the address opens on the server's computer alone, and no phone
 * could open it — the documents' "새 기기 로그인" window's words
 * (LocalAddressHint.tsx's OutsideAccessFirst): that outside access comes
 * first, the way there for the server's administrator, and for anyone else
 * whom to ask.
 */
export function outsideAccessFirst(language?: string): { line: string; fix: string; href: string; ask: string } {
  const word = wordsIn(languageRead(language));
  return { line: word("devicesFirst"), fix: word("turnOn"), href: serverAdminFromHere("server-tunnel"), ask: word("askAdministrator") };
}
