// Leafen Drive's office screens for the signed-in person, in their language: a
// kind's home, /office/<kind>, an editor's page, /office/<kind>/d/<file>/edit,
// and an outside editor's, /office/outside/<editor>/d/<file>/edit; a
// presentation's presenter view, /office/presentation/d/<file>/present, and
// where its audience asks, /office/qa/<code>, signed in or not as its session
// lets; a file published to the web, /office/p/<token>, read by whoever it
// was published to; and, for a frame out of sight, a file's picture or pages drawn, and
// its editor's engine to print it from, /office/<kind>/d/<file>/picture,
// …/pages and …/print.
import { useEffect, useRef, useState } from "react";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { followSessionRenewals, followStoredSession, loadSession } from "@leafen/shared-web/authSessionStore";
import { leaveForSignIn } from "@leafen/shared-web/commonSignIn";
import { turnPage } from "@leafen/shared-web/readingSides";
import { useAccountLanguage } from "./accountLanguage";
import { signInAnewOnceEnded, signInTaken } from "@leafen/shared-web/signedInRequests";
import { useAppearance } from "./appearance";
import { AudiencePage } from "./AudiencePage";
import { Editor } from "./Editor";
import { HangulEditor } from "./HangulEditor";
import { Home } from "./Home";
import { OutsideEditor } from "./OutsideEditor";
import { PicturePage, type Drawn } from "./PicturePage";
import { PresenterView } from "./PresenterView";
import { PublishedPage } from "./PublishedPage";
import { PrintPage } from "./PrintPage";
import { SendPage } from "./SendPage";
import { EarlierUnsent } from "./EarlierUnsent";
import { KeepsAsked } from "./keepingAsked";
import { ServerBand } from "./ServerBand";
import { SignedOut } from "./SignedOut";
import { fileOpenToAnyone, NoOneSignedIn, sessionOpenToAnyone } from "./openToAnyone";
import { homeKinds, type HomeKind } from "./kinds";
import { t, useLanguage } from "./i18n";
import { useUnsaved } from "./unsaved";

/**
 * Once the sign-in ended it signs in anew; a file being edited stays open, and a file published to the web is read as
 * anyone reads it (PublishedPage.tsx). A file, or a presentation's questions, opened with a sign-in that had ended is
 * read with none where it is open to anyone. Started with the sign-in the page starts with (main.tsx).
 */
export const signInAnew = () => publishedAt(window.location.pathname) === null
  && signInAnewOnceEnded({ onlyOpening: fileOf(window.location.pathname) !== null, openToAnyone });

async function openToAnyone(): Promise<boolean> {
  if (signInTaken()) return false;
  const file = fileOf(window.location.pathname), code = askedAt(window.location.pathname);
  return file ? fileOpenToAnyone(file.id) : code !== null && sessionOpenToAnyone(code);
}

function useSession(): Session | null {
  const [session, setSession] = useState<Session | null>(() => loadSession());
  useEffect(() => followStoredSession(() => session, setSession), [session]);
  useEffect(() => (session ? followSessionRenewals(session) : undefined), [session]);
  return session;
}

/** The file an editor's address names, and whether it is the Hangul editor's. */
function fileOf(path: string): { id: string; hangul: boolean } | null {
  const match = /^\/office\/(document|spreadsheets|presentation|hwp)\/d\/([^/]+)\/edit\/?$/u.exec(path);
  return match ? { id: decodeURIComponent(match[2]), hangul: match[1] === "hwp" } : null;
}

/** The outside editor and the file its address names. */
function outsideOf(path: string): { editor: string; file: string } | null {
  const match = /^\/office\/outside\/([^/]+)\/d\/([^/]+)\/edit\/?$/u.exec(path);
  return match ? { editor: decodeURIComponent(match[1]), file: decodeURIComponent(match[2]) } : null;
}

/** The file an address of its picture or its pages names. */
function picturedOf(path: string): { kind: HomeKind; file: string; what: Drawn } | null {
  const match = /^\/office\/(document|spreadsheets|presentation|hwp)\/d\/([^/]+)\/(picture|pages)\/?$/u.exec(path);
  return match ? { kind: match[1] as HomeKind, file: decodeURIComponent(match[2]), what: match[3] as Drawn } : null;
}

/** The file whose changes on this device an address sends to the drive. */
function sentOf(path: string): string | null {
  const match = /^\/office\/(?:document|spreadsheets|presentation|hwp)\/d\/([^/]+)\/send\/?$/u.exec(path);
  return match && decodeURIComponent(match[1]);
}

/** The file a page that reads it prints from a frame. */
function printedOf(path: string): string | null {
  const match = /^\/office\/(?:document|spreadsheets|presentation)\/d\/([^/]+)\/print\/?$/u.exec(path);
  return match && decodeURIComponent(match[1]);
}

/** The file published to the web an address names, by its token. */
const publishedAt = (path: string) => /^\/office\/p\/([A-Za-z0-9_-]+)\/?$/u.exec(path)?.[1] ?? null;

/** The session an audience's address names, and the presentation a presenter view's. */
const askedAt = (path: string) => /^\/office\/qa\/([a-z0-9]+)\/?$/u.exec(path)?.[1] ?? null;
const presentedOf = (path: string) => {
  const match = /^\/office\/presentation\/d\/([^/]+)\/present\/?$/u.exec(path);
  return match && decodeURIComponent(match[1]);
};

/** The kind a home's address names. */
function homeOf(path: string): HomeKind | null {
  const match = /^\/office\/([a-z]+)\/?$/u.exec(path);
  return match && (homeKinds as string[]).includes(match[1]) ? (match[1] as HomeKind) : null;
}

export function App() {
  const signedIn = useSession();
  // An editor with something unsaved stays with the person who opened the file, whoever signs out or in meanwhile in
  // another tab (SignedOut.tsx); all of it saved, the page is whoever's is signed in.
  const unsaved = useUnsaved();
  const person = useRef(signedIn);
  if (!unsaved || !person.current || signedIn?.user.id === person.current.user.id) person.current = signedIn;
  const session = person.current;
  const language = useAccountLanguage(session?.user.id ?? "");
  const spoken = useLanguage(language);
  useAppearance(session?.user.id ?? "", homeOf(window.location.pathname) !== null);
  useEffect(() => turnPage(language), [language]);
  // The file an editor opens, as the page's address names it once for the person: one that goes on with another — a copy, or
  // what a file made on this device became — changes the address, and has that file open already.
  const opened = useRef<{ by: string; file: ReturnType<typeof fileOf> } | null>(null);
  if (opened.current?.by !== (session?.user.id ?? "")) opened.current = { by: session?.user.id ?? "", file: fileOf(window.location.pathname) };
  const { file } = opened.current!;
  // A home opened signed out goes straight to signing in and comes back to it; a file's page says so.
  const leaving = !session && homeOf(window.location.pathname) !== null;
  useEffect(() => void (leaving && leaveForSignIn()), [leaving]);
  if (!spoken) return null;
  const asked = askedAt(window.location.pathname);
  if (asked) return <AudiencePage key={session?.user.id ?? ""} code={asked} signedIn={Boolean(session)} />;
  const published = publishedAt(window.location.pathname);
  if (published) return <PublishedPage token={published} embedded={new URLSearchParams(window.location.search).get("embedded") === "true"} language={language} />;
  if (!session) {
    if (leaving) return null;
    return <NoOneSignedIn file={fileOf(window.location.pathname)?.id ?? null} />;
  }
  // Someone else signing in in another tab starts the screen anew as them:
  // an editor lets the file go as the one who held it and opens it again.
  // Signed in, the band of the server's standing is over every screen, and what an earlier version left here of a file.
  const home = homeOf(window.location.pathname);
  const outside = outsideOf(window.location.pathname);
  const pictured = picturedOf(window.location.pathname);
  const sent = sentOf(window.location.pathname);
  if (sent) return <SendPage fileId={sent} />;
  const printed = printedOf(window.location.pathname);
  if (printed) return <PrintPage fileId={printed} />;
  if (pictured) return <PicturePage kind={pictured.kind} fileId={pictured.file} what={pictured.what} language={language} />;
  const presented = presentedOf(window.location.pathname);
  if (presented) return <PresenterView fileId={presented} />;
  return (
    <>
      <ServerBand />
      <EarlierUnsent key={session.user.id} user={session.user.id} />
      <KeepsAsked user={session.user.id} />
      {signedIn && signedIn.user.id !== session.user.id && <SignedOut email={session.user.email} now={signedIn.user.email} />}
      {home ? (
        <Home key={session.user.id} kind={home} session={session} language={language} />
      ) : outside ? (
        <OutsideEditor key={session.user.id} editorId={outside.editor} fileId={outside.file} session={session} language={language} />
      ) : !file ? (
        <main className="office-message">{t("editor.notFound")}</main>
      ) : file.hangul ? (
        <HangulEditor key={session.user.id} fileId={file.id} session={session} language={language} />
      ) : (
        <Editor key={session.user.id} fileId={file.id} session={session} language={language} />
      )}
    </>
  );
}
