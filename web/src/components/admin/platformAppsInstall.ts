import type { AppCatalogEntry } from "@/appPlatformWire.generated";
import type { Session } from "@/types";
import type { PlatformInstalled } from "./platformAskedApi";
import type { PlatformGuestsSaid, PlatformPackageAbout } from "./platformAppsApi";
import { platformAnswered as answered } from "./platformAnswered";
import { fetchSignedIn } from "../../../../shared-web/src/signedInRequests";

// An app on the app platform read for its review and installed: from a
// package's file, from a GitHub release and from a catalog the server trusts.

/**
 * What an install says of the app beside its package: an unsigned one's maker
 * trusted, its guest links as the review's line was left (none where it had
 * none), what can't be undone in another app that was ticked, the boxes that
 * start empty that were ticked (let), the parts left closed by theirs
 * (close), who may use one installed for the first time (none to leave it as
 * the review said), and whether people may give it accounts of theirs (none
 * where the review has no box for it).
 */
export type PlatformInstallAnswers = {
  trust: boolean; guests?: PlatformGuestsSaid; open?: string[]; let?: string[]; close?: string[]; who?: "everyone" | "me"; credentials?: "on" | "off";
};

function installQuery({ trust, guests, open = [], let: ticked = [], close = [], who, credentials }: PlatformInstallAnswers): string {
  const query = new URLSearchParams([...(trust ? [["trust", "unsigned"]] : []), ...(guests === undefined ? [] : [["guests", guests]]),
    ...open.map((each) => ["open", each]), ...ticked.map((each) => ["let", each]), ...close.map((each) => ["close", each]), ...(who ? [["who", who]] : []),
    ...(credentials ? [["credentials", credentials]] : [])]).toString();
  return query && `?${query}`;
}

/** A release on GitHub read for its review: what its package is, the file it is, and its checksum the install names. */
export type PlatformGitHubAbout = PlatformPackageAbout & { sha256: string; file?: string };

/**
 * A GitHub release to read: one named by its address — "owner/name", or the
 * address of its repository, a release or its package — or the newest
 * release of the repository an installed app came from, by its slug.
 */
export type PlatformGitHubRelease = { address: string } | { app: string };

/** An app on the app platform in a GitHub release, read without installing it. */
export async function readPlatformGitHub(session: Session, release: PlatformGitHubRelease, signal?: AbortSignal) {
  return answered<PlatformGitHubAbout>(await fetchSignedIn("/a/_platform/api/apps/from-github", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(release), signal,
  }, session));
}

/** Installs the release read, if its package is still the one whose checksum the review read; an unsigned one only with its maker trusted. */
export async function installPlatformGitHub(session: Session, release: PlatformGitHubRelease, sha256: string, answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps/from-github${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ ...release, sha256 }),
  }, session));
}

/** An app a link brought that waits for the administrator: its bringing in, its part there, and what it is called. */
export type PlatformBrought = { bringIn: string; part: number; name: string };

const broughtPath = ({ bringIn, part }: PlatformBrought) => `/a/_platform/api/apps/brought/${encodeURIComponent(bringIn)}/${part}`;

/** What an app a link brought is, read from its package — from Leafen's list where that has it — without installing it. */
export async function checkPlatformBrought(session: Session, brought: PlatformBrought, signal?: AbortSignal) {
  return answered<PlatformPackageAbout & { digest: string }>(await fetchSignedIn(`${broughtPath(brought)}/check`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: "{}", signal,
  }, session));
}

/** Installs it, the package whose digest the review read; an unsigned one only with its maker trusted. */
export async function installPlatformBrought(session: Session, brought: PlatformBrought, digest: string, answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`${broughtPath(brought)}${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ digest }),
  }, session));
}

/** What a package's file is, read without installing it. */
export async function checkPlatformPackage(session: Session, file: Blob, signal?: AbortSignal) {
  return answered<PlatformPackageAbout>(await fetchSignedIn("/a/_platform/api/apps/check", {
    method: "POST", headers: { "Content-Type": "application/zip" }, body: file, signal,
  }, session));
}

/** Installs a package's file; an unsigned one only with its maker trusted. */
export async function installPlatformPackage(session: Session, file: Blob, answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/zip" }, body: file,
  }, session));
}

/** Installs, or updates, an app a trusted catalog lists: the server holds the package it downloads to the entry. */
export async function installPlatformFromCatalog(session: Session, app: Pick<AppCatalogEntry, "catalogId" | "id">, digest: string,
  answers: PlatformInstallAnswers) {
  return answered<PlatformInstalled>(await fetchSignedIn(`/a/_platform/api/apps/from-catalog${installQuery(answers)}`, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ catalog: app.catalogId, app: app.id, digest }),
  }, session));
}

/** What a catalog's package for an app is, read from the package itself, with its digest for the install. */
export async function checkPlatformFromCatalog(session: Session, app: Pick<AppCatalogEntry, "catalogId" | "id">, signal?: AbortSignal) {
  return answered<PlatformPackageAbout & { digest: string }>(await fetchSignedIn("/a/_platform/api/apps/from-catalog/check", {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ catalog: app.catalogId, app: app.id }), signal,
  }, session));
}
