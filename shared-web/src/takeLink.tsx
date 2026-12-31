// The part of every share window that lets other Leafens take what is shared by a link: a page's or a database's, the
// workspace's settings, a channel's details, the drive's share window, an app's, and an app's own thing set up in it —
// one window for all of them, given the thing alone. Off at first, whatever else is open: publishing to the web turns
// neither on nor off by it.
//
// Turned on, it says what would go and what would stay, and who goes as which role, before anything is made; the button
// makes the file and its link in the same place. The link gives what was there as it was made, and says from when; it is
// made anew at the same address when they say so. Turned off, it gives nothing from that moment, and on again is another.
// Several things go by one link: another is added by its own link (thingAt).
//
// Its place and shape are this file's; a service sets its colours by the custom properties of takeLink.css.
import { useCallback, useEffect, useId, useRef, useState, type ReactNode } from "react";
import { bringInBounds, bringInErrorCodes } from "./bringInWire.generated";
import { copyText } from "./copyText";
import { fieldEnter, imeComposing } from "./fieldKeyBoundary";
import { CheckIcon, CloseIcon, CopyIcon, DownloadIcon, ForwardIcon, PlusIcon, RefreshIcon, ShieldIcon, WarningIcon } from "./icons";
import { serverAdminFromHere, useServerAdministrator } from "./serverAdministrator";
import {
  countsSaid, longAgo, needsSaid, shutSaid, shutTogether, together, useTakeLinkWords, useWhySaid, type TakeLinkWords,
} from "./takeLinkWords";
import { tellsApart } from "./takeLinkTells";

import {
  endLink, fileOf, linksOf, makeLink, NotTaken, offersOf, readLink, renewLink, submitAddress, thingAt, thingsMost,
  type Contents, type Follows, type Offered, type OfferedRole, type Reach, type TakeLinkMade, type Thing,
} from "./takeLinkAsks";
import "./takeLink.css";

/** How often a link being made is asked after. */
const lookEvery = 1_200;
/** How long "Copied" stands. */
const copiedFor = 2_000;

const same = (one: Thing, other: Thing) => one.kind === other.kind && one.id === other.id;
const service = (kind: string) => kind.slice(0, kind.indexOf("."));
const nameless = () => "";
const submitElsewhere = (linkId: string) => void window.open(submitAddress(linkId), "_blank", "noopener");

/** An address only a Tailscale network's people open: its names, and the addresses it gives (100.64.0.0/10). */
const tailnet = (address: string) => {
  try {
    const { hostname } = new URL(address), [first, second] = hostname.split(".").map(Number);
    return hostname.endsWith(".ts.net") || (first === 100 && second >= 64 && second < 128);
  } catch {
    return false;
  }
};

export function TakeLink({ things, language, nameOf = nameless, onSubmit = submitElsewhere }: {
  things: Thing[]; language?: string;
  /** Someone's name here by their account, "" where the service knows none, for the sharer alone. */
  nameOf?: (account: string) => string;
  /** Opens the window that asks for Leafen's reviewed list with a link, in place of the pages' in a tab of its own. */
  onSubmit?: (linkId: string) => void;
}) {
  const say = useTakeLinkWords(language);
  return say ? <TakeLinkSaid things={things} say={say} nameOf={nameOf} onSubmit={onSubmit} /> : null;
}

function TakeLinkSaid({ things, say, nameOf, onSubmit }: { things: Thing[]; say: TakeLinkWords; nameOf: (account: string) => string; onSubmit: (linkId: string) => void }) {
  const first = things[0];
  // Null until the server says whether there is one.
  const [link, setLink] = useState<TakeLinkMade | null | undefined>(undefined);
  const [choosing, setChoosing] = useState(false);
  const [ended, setEnded] = useState(false);
  const [failure, setFailure] = useState("");
  const [busy, setBusy] = useState(false);
  const live = useRef(true);
  useEffect(() => {
    live.current = true;
    return () => void (live.current = false);
  }, []);
  const refused = useCallback((error: unknown) => {
    if (live.current) setFailure(error instanceof NotTaken && error.said ? error.said : say("unanswered"));
  }, [say]);
  const kind = first?.kind ?? "", id = first?.id ?? "";
  const read = useCallback(() => {
    setFailure("");
    void linksOf({ kind, id }).then((links) => live.current && setLink(links[0] ?? null), refused);
  }, [kind, id, refused]);
  useEffect(read, [read]);
  // One being made goes on by itself on the server; it is asked after till it is there.
  const making = link?.state === "packing" ? link.id : "";
  useEffect(() => {
    if (!making) return undefined;
    const timer = window.setInterval(() => void readLink(making).then((now) => live.current && setLink(now), () => undefined), lookEvery);
    return () => window.clearInterval(timer);
  }, [making]);
  const run = async (does: () => Promise<void>) => {
    setBusy(true);
    setFailure("");
    await does().catch(refused);
    if (live.current) setBusy(false);
  };
  const on = choosing || Boolean(link);
  const turn = () => {
    setEnded(false);
    if (!on) return setChoosing(true);
    if (!link) return setChoosing(false);
    return void run(async () => {
      await endLink(link.id);
      setLink(null);
      setChoosing(false);
      setEnded(true);
    });
  };
  const title = useId();
  return (
    <section className="leafen-take" aria-labelledby={title} data-take-link={link ? link.state : choosing ? "choosing" : "off"}>
      <div className="leafen-take-head">
        <ForwardIcon size={20} />
        <span id={title}>{say("title")}</span>
        <button type="button" role="switch" className="leafen-take-switch" aria-checked={on} aria-labelledby={title} disabled={busy || link === undefined} onClick={turn}
          data-take-link-switch><span /></button>
      </div>
      <p className="leafen-take-about" role={ended ? "status" : undefined}>{say(ended ? "ended" : "about")}</p>
      {link ? <Made link={link} say={say} busy={busy}
        onRenew={(follow) => void run(async () => setLink(await renewLink(link.id, follow === undefined ? {} : { follow })))} onSubmit={onSubmit} onFailure={refused} />
        : choosing ? <Choosing things={things} say={say} nameOf={nameOf} onMade={(made) => {
          setLink(made);
          setChoosing(false);
        }} /> : null}
      {failure ? (
        <p className="leafen-take-failure" role="alert" data-take-link-failure>
          {failure} {link === undefined ? <button type="button" className="leafen-take-words" onClick={read}>{say("again")}</button> : null}
        </p>
      ) : null}
    </section>
  );
}

function Line({ name, children }: { name: string; children: ReactNode }) {
  return children ? <div className="leafen-take-line"><dt>{name}</dt><dd>{children}</dd></div> : null;
}

const goesNothing = (offers: Offered["offers"]) => offers.every(({ goes }) => (goes.counts ?? []).every(({ n }) => n === 0));

/** What would go, what stays, what comes in turned off and what the other Leafen needs. */
function Goes({ offers, say }: { offers: Offered["offers"]; say: TakeLinkWords }) {
  return (
    <dl className="leafen-take-lines" data-take-link-goes>
      <Line name={say("goes")}>{goesNothing(offers) ? say("nothingGoes") : countsSaid(together(offers.map(({ goes }) => goes.counts)), say)}</Line>
      <Line name={say("stays")}>{countsSaid(together(offers.map(({ stays }) => stays)), say)}</Line>
      <Line name={say("shut")}>{shutSaid(shutTogether(offers.map(({ goes }) => goes)), say)}</Line>
      <Line name={say("needs")}>{needsSaid(offers.flatMap(({ needs }) => needs ?? []), say)}</Line>
    </dl>
  );
}

/** What is told of what goes, a line each: only what whoever shares it may not think of. */
function Told({ goes, roles, say }: { goes: Contents[]; roles: number; say: TakeLinkWords }) {
  const counts = new Map<string, number>();
  for (const { of, n } of goes.flatMap((one) => one.counts ?? [])) if (tellsApart.has(of)) counts.set(of, (counts.get(of) ?? 0) + n);
  const risky = goes.reduce((all, one) => all + (one.risky?.length ?? 0), 0);
  const lines = [
    ...[...counts].map(([of, count]) => say(`tell.${of}` as Parameters<TakeLinkWords>[0], { count })),
    ...(risky ? [say("tell.risky", { count: risky })] : []),
    ...(roles ? [say("tell.names")] : []),
  ];
  return lines.length ? <ul className="leafen-take-told" data-take-link-told>{lines.map((line) => <li key={line}>{line}</li>)}</ul> : null;
}

/** What would go, before anything is made: seen, named, with another thing added or the content left out, and made. */
function Choosing({ things: given, say, nameOf, onMade }: { things: Thing[]; say: TakeLinkWords; nameOf: (account: string) => string; onMade: (link: TakeLinkMade) => void }) {
  const [things, setThings] = useState(given);
  const [shapeOnly, setShapeOnly] = useState(false);
  const [follows, setFollows] = useState(false);
  const [seen, setSeen] = useState<Offered & { things: Thing[] } | null>(null);
  const [failure, setFailure] = useState("");
  const [title, setTitle] = useState<string | null>(null);
  const [words, setWords] = useState("");
  const [names, setNames] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const turn = useRef(0);
  const refusal = (error: unknown) => (error instanceof NotTaken && error.said ? error.said : say("unanswered"));
  // The last thing asked is what is shown. One that can't be added is put away again, and why is said where it was.
  const look = async (next: Thing[], shape: boolean): Promise<string> => {
    const mine = (turn.current += 1), tooMany = next.length > thingsMost ? say("tooMany", { count: thingsMost }) : "";
    setFailure(next === given ? tooMany : "");
    if (tooMany) return tooMany;
    try {
      const answer = await offersOf(next, shape);
      if (mine !== turn.current) return "";
      setThings(next);
      setShapeOnly(shape);
      setSeen({ things: next, ...answer });
      return "";
    } catch (error) {
      if (mine !== turn.current) return "";
      const why = refusal(error);
      if (next.length <= given.length || next.length < things.length) setFailure(why);
      return why;
    }
  };
  const looked = useRef(false);
  useEffect(() => {
    if (looked.current) return;
    looked.current = true;
    void look(given, false);
  });
  const body = useRef<HTMLDivElement>(null), shown = Boolean(seen);
  // Under the fold of a window that scrolls, what was just turned on comes up.
  useEffect(() => {
    if (shown) body.current?.closest(".leafen-take")?.scrollIntoView({ block: "nearest", behavior: "smooth" });
  }, [shown]);
  if (!seen) {
    return failure ? (
      <p className="leafen-take-failure" role="alert" data-take-link-failure>
        {failure} {given.length > thingsMost ? null : <button type="button" className="leafen-take-words" onClick={() => void look(things, shapeOnly)}>{say("again")}</button>}
      </p>
    ) : <div className="leafen-take-coming" aria-busy="true" />;
  }
  const { offers } = seen, goes = offers.map((offer) => offer.goes);
  const roles = [...new Map(offers.flatMap((offer) => offer.roles ?? []).map((role) => [role.id, role])).values()];
  const named = title ?? offers[0]?.title ?? "", shapes = [...new Set(seen.things.filter((_, at) => offers[at]?.shape).map(({ kind }) => service(kind)))];
  const make = async () => {
    setBusy(true);
    setFailure("");
    try {
      onMade(await makeLink({ things: seen.things, title: named.trim() || offers[0]?.title || "", words: words.trim(), shapeOnly, follow: seen.follows === "made" && seen.canFollow && follows,
        roles: roles.map(({ id, name }) => ({ id, name: (names[id] ?? name).trim() || name })) }));
    } catch (error) {
      setFailure(refusal(error));
      setBusy(false);
    }
  };
  const nothing = goesNothing(offers);
  return (
    <div ref={body} className="leafen-take-body">
      {offers.length > 1 ? (
        <ul className="leafen-take-things" data-take-link-things>
          {offers.map((offer, at) => (
            <li key={`${seen.things[at].kind} ${seen.things[at].id}`}>
              <span dir="auto">{offer.title}</span><small>{countsSaid(offer.goes.counts, say)}</small>
              {at === 0 ? null : (
                <button type="button" className="leafen-take-mark" aria-label={say("moreOut", { name: offer.title })} title={say("moreOut", { name: offer.title })} disabled={busy}
                  onClick={() => void look(things.filter((_, other) => other !== at), shapeOnly)}><CloseIcon size={14} /></button>
              )}
            </li>
          ))}
        </ul>
      ) : null}
      <Goes offers={offers} say={say} />
      <Told goes={goes} roles={roles.length} say={say} />
      {shapes.length ? (
        <label className="leafen-take-shape">
          <input type="checkbox" checked={shapeOnly} disabled={busy} onChange={(event) => void look(things, event.target.checked)} data-take-link-shape />
          <span>{say("shape")}<small>{shapes.map((of) => say(`shapeAbout.${of === "messenger" || of === "apps" ? of : "pages"}`)).join(" ")}</small></span>
        </label>
      ) : null}
      <Follow things={seen.things} follows={seen.follows === "site" ? "site" : follows ? "on" : "made"} can={seen.canFollow} say={say} busy={busy} onFollow={setFollows} />
      {roles.length ? <Roles roles={roles} names={names} say={say} busy={busy} nameOf={nameOf} onName={(id, name) => setNames((all) => ({ ...all, [id]: name }))} /> : null}
      <Another say={say} busy={busy} onThing={async (thing) => {
        if (things.some((one) => same(one, thing))) return say("moreAlready");
        return look([...things, thing], shapeOnly);
      }} />
      <label className="leafen-take-field"><span>{say("name")}</span>
        <input value={named} maxLength={bringInBounds.titleRunes} dir="auto" disabled={busy} onChange={(event) => setTitle(event.target.value)} data-take-link-title /></label>
      <label className="leafen-take-field"><span>{say("words")}</span>
        <input value={words} maxLength={bringInBounds.wordsRunes} dir="auto" placeholder={say("wordsHint")} disabled={busy} onChange={(event) => setWords(event.target.value)} data-take-link-words /></label>
      <Outside reach={seen.reach} address={window.location.origin} say={say} />
      {failure ? <p className="leafen-take-failure" role="alert" data-take-link-failure>{failure}</p> : null}
      <button type="button" className="leafen-take-make" disabled={busy || nothing} onClick={() => void make()} data-take-link-make>{say("make")}</button>
    </div>
  );
}

/**
 * Whether what is changed later goes too. Of what is all on the web it does ("site"), as everyone sees it changed there;
 * of anything else only as its maker turns it on, who is told that what is written there from then on goes. What can't
 * follow, as what is set up in an app, has nothing to turn on.
 */
function Follow({ things, follows, can, say, busy, made, onFollow }: {
  things: Thing[]; follows: Follows; can: boolean; say: TakeLinkWords; busy: boolean;
  /** Of a link there is, which says by its age what goes while it is off. */
  made?: boolean;
  onFollow: (follows: boolean) => void;
}) {
  if (follows === "site") return <p className="leafen-take-about" data-take-link-follows="site">{say("followsSite")}</p>;
  if (!can) return made ? null : <p className="leafen-take-about" data-take-link-follows="made">{say("followsMade")}</p>;
  const on = say(things.every(({ kind }) => kind === "apps.app") ? "followsOn.apps" : "followsOn");
  return (
    <label className="leafen-take-shape">
      <input type="checkbox" checked={follows === "on"} disabled={busy} onChange={(event) => onFollow(event.target.checked)} data-take-link-follows={follows} />
      <span>{say("follows")}{follows === "on" || !made ? <small role={follows === "on" ? "status" : undefined}>{follows === "on" ? on : say("followsMade")}</small> : null}</span>
    </label>
  );
}

/** The people in it, each by the role they go as, named here as whoever takes it reads it. */
function Roles({ roles, names, say, busy, nameOf, onName }: {
  roles: OfferedRole[]; names: Record<string, string>; say: TakeLinkWords; busy: boolean; nameOf: (account: string) => string; onName: (id: string, name: string) => void;
}) {
  return (
    <fieldset className="leafen-take-roles" data-take-link-roles>
      <legend>{say("roles")}</legend>
      <p>{say("rolesAbout")}</p>
      {roles.map(({ id, name, userId }) => {
        const person = nameOf(userId);
        return (
          <label key={id}>
            {person ? <span dir="auto">{person}</span> : null}
            <input value={names[id] ?? name} maxLength={bringInBounds.roleNameRunes} dir="auto" disabled={busy} aria-label={person ? say("roleOf", { person }) : say("role")}
              onChange={(event) => onName(id, event.target.value)} data-take-link-role={id} />
          </label>
        );
      })}
    </fieldset>
  );
}

/** Adds another thing by its link. */
function Another({ say, busy, onThing }: { say: TakeLinkWords; busy: boolean; onThing: (thing: Thing) => Promise<string> }) {
  const [typed, setTyped] = useState<string | null>(null);
  const [why, setWhy] = useState("");
  const [asking, setAsking] = useState(false);
  const opener = useRef<HTMLButtonElement>(null), told = useId();
  const close = () => {
    setTyped(null);
    setWhy("");
    window.setTimeout(() => opener.current?.focus());
  };
  if (typed === null) {
    return <button ref={opener} type="button" className="leafen-take-words leafen-take-more" disabled={busy} onClick={() => setTyped("")} data-take-link-more>
      <PlusIcon size={16} />{say("more")}</button>;
  }
  const add = async () => {
    const thing = thingAt(typed);
    if (!thing) return setWhy(say("moreNot"));
    setAsking(true);
    const refused = await onThing(thing);
    setAsking(false);
    return refused ? setWhy(refused) : close();
  };
  return (
    <div className="leafen-take-another">
      <p id={told}>{say("moreAbout")}</p>
      <div>
        <input value={typed} autoFocus aria-label={say("more")} aria-describedby={told} aria-invalid={why ? true : undefined} disabled={asking} spellCheck={false} dir="ltr"
          onChange={(event) => {
            setTyped(event.target.value);
            setWhy("");
          }}
          onKeyDown={(event) => {
            if (imeComposing(event)) return;
            if (fieldEnter(event)) {
              event.preventDefault();
              void add();
            } else if (event.key === "Escape") {
              event.preventDefault();
              event.stopPropagation();
              close();
            }
          }} data-take-link-address />
        <button type="button" className="leafen-take-press" disabled={asking || !typed.trim()} onClick={() => void add()} data-take-link-add>{say("moreAdd")}</button>
        <button type="button" className="leafen-take-press" onClick={close}>{say("moreCancel")}</button>
      </div>
      {why ? <p className="leafen-take-failure" role="alert">{why}</p> : null}
    </div>
  );
}

/** Where the link opens, said where not everyone can: and what to do about it. */
function Outside({ reach, address, say }: { reach: Reach; address: string; say: TakeLinkWords }) {
  const administrator = useServerAdministrator();
  if (reach === "anywhere") return null;
  return (
    <div className="leafen-take-outside" role="note" data-take-link-reach={reach}>
      <WarningIcon size={16} />
      <p>
        {say(reach === "here" ? "reach.here" : tailnet(address) ? "reach.tailnet" : "reach.network")} {say("reachFile")}{" "}
        {administrator ? <a href={serverAdminFromHere("server-tunnel")}>{say("reachTurnOn")}</a> : say("reachAsk")}
      </p>
    </div>
  );
}

/**
 * A link that gives nothing now, and why: it goes on by itself once that is over. One of a page taken off the web can go
 * on as one of what isn't there, which gives more than its readers saw: what goes is shown again first.
 */
function Stopped({ link, say, busy, onRenew }: { link: TakeLinkMade; say: TakeLinkWords; busy: boolean; onRenew: (follow?: boolean) => void }) {
  const why = useWhySaid(link.failure, say.language), [offers, setOffers] = useState<Offered["offers"] | null>(null);
  const unpublished = link.failure?.code === bringInErrorCodes.linkUnpublished;
  const { things, shapeOnly } = link;
  useEffect(() => {
    let live = true;
    if (unpublished) void offersOf(things, shapeOnly).then((seen) => live && setOffers(seen.offers), () => undefined);
    return () => void (live = false);
    // The link's things stay as they were made, read again or not.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [unpublished, link.id]);
  return (
    <div className="leafen-take-body">
      <p className="leafen-take-failure" role="alert" data-take-link-failure>{link.state === "failed" ? `${say("failed")} ` : null}{why}</p>
      {offers ? <>
        <p className="leafen-take-about">{say("unpublishedAbout")}</p>
        <Goes offers={offers} say={say} />
      </> : null}
      {unpublished ? offers ? <button type="button" className="leafen-take-press" disabled={busy} onClick={() => onRenew(false)} data-take-link-unpublished>{say("unpublished")}</button> : null
        : link.state === "failed" ? <button type="button" className="leafen-take-press" disabled={busy} onClick={() => onRenew()} data-take-link-renew>{say("again")}</button> : null}
    </div>
  );
}

/** The link as it stands: being made, there to copy, or giving nothing for now. */
function Made({ link, say, busy, onRenew, onSubmit, onFailure }: {
  link: TakeLinkMade; say: TakeLinkWords; busy: boolean;
  /** Has it give what is there now; from then on too, or not, where said. */
  onRenew: (follow?: boolean) => void;
  onSubmit: (linkId: string) => void;
  onFailure: (error: unknown) => void;
}) {
  const [copied, setCopied] = useState(false);
  const [saving, setSaving] = useState(false);
  const field = useRef<HTMLInputElement>(null);
  const copy = useCallback(async () => {
    if (await copyText(link.address)) setCopied(true);
  }, [link.address]);
  useEffect(() => {
    if (!copied) return undefined;
    const timer = window.setTimeout(() => setCopied(false), copiedFor);
    return () => window.clearTimeout(timer);
  }, [copied]);
  // Just made, it is copied: a browser lets a page that was pressed a moment ago alone copy.
  const waited = useRef(link.state === "packing" && !link.madeAt);
  useEffect(() => {
    if (link.state !== "on" || !waited.current) return;
    waited.current = false;
    if (navigator.userActivation?.isActive) void copy();
    field.current?.focus();
  }, [link.state, copy]);
  // One that gives what is there now is made anew by itself as someone takes it, and stands meanwhile.
  if (link.state === "packing" && (link.follows === "made" || !link.about)) {
    return (
      <div className="leafen-take-body" role="status">
        <p className="leafen-take-making"><span className="leafen-take-spin" aria-hidden="true" />{say(link.madeAt ? "renewing" : "making")}</p>
        <p className="leafen-take-about">{say("makingAbout")}</p>
      </div>
    );
  }
  if (link.state === "failed" || link.state === "stopped") return <Stopped link={link} say={say} busy={busy} onRenew={onRenew} />;
  const save = async () => {
    setSaving(true);
    try {
      const at = URL.createObjectURL(await fileOf(link.id)), press = document.createElement("a");
      Object.assign(press, { href: at, download: `${link.title.replace(/[\\/:*?"<>|\u0000-\u001f]+/gu, " ").trim() || "Leafen"}.leafenshare` });
      press.click();
      window.setTimeout(() => URL.revokeObjectURL(at), 60_000);
    } catch (error) {
      onFailure(error);
    }
    setSaving(false);
  };
  const parts = link.about?.parts ?? [], old = Date.now() - link.madeAt >= 60_000;
  return (
    <div className="leafen-take-body">
      {!link.address ? <p className="leafen-take-about" data-take-link-lost>{say("addressLost")}</p> : (
        <div className="leafen-take-address">
          <input ref={field} readOnly dir="ltr" value={link.address} aria-label={say("link")} data-take-link-link
            onFocus={({ currentTarget }) => {
              currentTarget.select();
              // Chosen, a field shows its end: the address is read from its start.
              window.requestAnimationFrame(() => (currentTarget.scrollLeft = 0));
            }} />
          <button type="button" className="leafen-take-press" onClick={() => void copy()} data-take-link-copy>
            {copied ? <CheckIcon size={16} /> : <CopyIcon size={16} />}{say(copied ? "copied" : "copy")}</button>
        </div>
      )}
      {link.follows !== "made" ? null : (
        <p className="leafen-take-about" data-take-link-made>
          {old ? say("made", { when: longAgo(link.madeAt, say.language) }) : say("madeNow")}{" "}
          {old ? <button type="button" className="leafen-take-words" disabled={busy} onClick={() => onRenew()} data-take-link-renew><RefreshIcon size={14} />{say("renew")}</button> : null}
        </p>
      )}
      <Follow things={link.things} follows={link.follows} can={link.canFollow} say={say} busy={busy} made onFollow={onRenew} />
      <Outside reach={link.reach} address={link.address} say={say} />
      <dl className="leafen-take-lines" data-take-link-goes>
        <Line name={say("goes")}>{countsSaid(together(parts.map((part) => part.holds.counts)), say)}</Line>
        <Line name={say("shut")}>{shutSaid(shutTogether(parts.map((part) => part.holds)), say)}</Line>
        <Line name={say("needs")}>{needsSaid(parts.flatMap((part) => part.needs ?? []), say)}</Line>
      </dl>
      <button type="button" className="leafen-take-words" disabled={saving} onClick={() => void save()} data-take-link-file><DownloadIcon size={16} />{say("file")}</button>
      {/* Apps have a list of their own, which their makers ask for from their repositories. */}
      {link.things.every(({ kind }) => kind === "apps.app") ? null : (
        <button type="button" className="leafen-take-words" onClick={() => onSubmit(link.id)} data-take-link-submit><ShieldIcon size={16} />{say("submit")}</button>
      )}
    </div>
  );
}
