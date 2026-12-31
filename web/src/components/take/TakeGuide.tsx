import { useEffect, useId, useRef, useState } from "react";
import { copyText } from "../../../../shared-web/src/copyText";
import type { About } from "../../../../shared-web/src/takeLinkAsks";
import { countsSaid, needsSaid, shutTogether, shutSaid, together, type TakeLinkWords } from "../../../../shared-web/src/takeLinkWords";
import { CheckIcon, Copy, Download, LinkIcon } from "@/icons/leafen";
import { fieldEnter, imeComposing } from "@/lib/fieldKeyBoundary";
import { LEAFEN_SITE_START_URL } from "@/lib/legalLinks";
import { ownWords } from "@/lib/textDirection";
import { bringAddress, bringInApp, keepLeafen, knownLeafen, leafenKept, leafenOrigin } from "./takeAddress";
import { fileStands } from "./takeRead";
import styles from "./TakeGuide.module.css";

/**
 * How to take what is shared into one's own Leafen, on the page its link opens (TakePage) and over a published page
 * ("가져오기", TakeGuideWindow): what it is, then the reader's own Leafen's address, which opens it there; the app;
 * the link, to paste into their start screen; the file; and where to get a Leafen.
 */
export function TakeGuide({ about, link, file, onChanged, say, heading, elsewhere = false }: {
  about: About; link: string;
  /** The address its file is downloaded from. */
  file: string;
  /** What it gives is something else by now: reads it again. */
  onChanged: () => void;
  say: TakeLinkWords;
  heading: string;
  /** Asked for beside this server's own workspaces, whose address isn't offered then. */
  elsewhere?: boolean;
}) {
  const [typed, setTyped] = useState(() => knownLeafen(elsewhere));
  const [keeps, setKeeps] = useState(leafenKept);
  const [why, setWhy] = useState("");
  const [copied, setCopied] = useState(false);
  const [fileWhy, setFileWhy] = useState(""), [asking, setAsking] = useState(false);
  const field = useRef<HTMLInputElement>(null), id = useId();
  useEffect(() => {
    if (!copied) return undefined;
    const timer = window.setTimeout(() => setCopied(false), 2_000);
    return () => window.clearTimeout(timer);
  }, [copied]);
  const go = (to: (origin: string, link: string) => string) => {
    const origin = leafenOrigin(typed);
    if (!origin) {
      setWhy(say(typed.trim() ? "page.addressNot" : "page.addressFirst"));
      field.current?.focus();
      return;
    }
    keepLeafen(keeps ? origin : "");
    window.location.assign(to(origin, link));
  };
  // A download that is refused says nothing on the page: whether the file shown can still be had is asked first.
  const download = async () => {
    setAsking(true);
    const stands = await fileStands(file);
    setAsking(false);
    setFileWhy(stands === "stands" ? "" : say(stands === "changed" ? "page.changed" : "page.fileNot"));
    if (stands === "changed") onChanged();
    if (stands !== "stands") return;
    const press = document.createElement("a");
    Object.assign(press, { href: file, download: "" });
    press.click();
  };
  const parts = about.parts, goes = countsSaid(together(parts.map((part) => part.holds.counts)), say), shut = shutSaid(shutTogether(parts.map((part) => part.holds)), say);
  const needs = needsSaid(parts.flatMap((part) => part.needs ?? []), say);
  const facts = [
    say("page.from", { place: new URL(link, window.location.href).host }),
    say("page.made", { date: new Intl.DateTimeFormat(say.language, { dateStyle: "medium" }).format(new Date(about.made)) }),
    ...(about.shapeOnly ? [say("page.shape")] : []),
  ];
  return (
    <div className={styles.guide} data-take-guide>
      <header>
        <p className={styles.kicker}>{say("page.take")}</p>
        <h1 id={heading} {...ownWords()}>{about.title}</h1>
        {about.words ? <p className={styles.words} {...ownWords()}>{about.words}</p> : null}
        <p className={styles.quiet}>{facts.join(" · ")}</p>
      </header>
      {goes || shut || needs ? (
        <dl className={styles.holds} data-take-guide-holds>
          {goes ? <div><dt>{say("page.goes")}</dt><dd>{goes}</dd></div> : null}
          {shut ? <div><dt>{say("page.shut")}</dt><dd>{shut}</dd></div> : null}
          {needs ? <div><dt>{say("page.needs")}</dt><dd>{needs}</dd></div> : null}
        </dl>
      ) : null}
      <div className={styles.address}>
        <label htmlFor={id}>{say("page.address")}</label>
        <div className={styles.addressRow}>
          <input ref={field} id={id} value={typed} dir="ltr" inputMode="url" autoComplete="url" autoCapitalize="none" spellCheck={false} placeholder={say("page.addressHint")}
            aria-invalid={why ? true : undefined} aria-describedby={why ? `${id}-why` : undefined} data-take-guide-address
            onChange={(event) => {
              setTyped(event.target.value);
              setWhy("");
            }}
            onKeyDown={(event) => {
              if (imeComposing(event) || !fieldEnter(event)) return;
              event.preventDefault();
              go(bringAddress);
            }} />
          <button type="button" className={styles.open} onClick={() => go(bringAddress)} data-take-guide-open>{say("page.open")}</button>
        </div>
        {why ? <p id={`${id}-why`} className={styles.why} role="alert">{why}</p> : null}
        <label className={styles.keep}>
          <input type="checkbox" checked={keeps} data-take-guide-keep onChange={(event) => {
            setKeeps(event.target.checked);
            if (!event.target.checked) keepLeafen("");
          }} />{say("page.remember")}
        </label>
      </div>
      <button type="button" className={styles.other} onClick={() => go(bringInApp)} data-take-guide-app><LinkIcon size="small" aria-hidden="true" />{say("page.app")}</button>
      <p className={styles.quiet}>{say("page.paste")}</p>
      <div className={styles.others}>
        <button type="button" className={styles.other} onClick={() => void copyText(link).then((done) => done && setCopied(true))} data-take-guide-copy>
          {copied ? <CheckIcon size="small" aria-hidden="true" /> : <Copy size="small" aria-hidden="true" />}{say(copied ? "copied" : "copy")}</button>
        <button type="button" className={styles.other} disabled={asking} onClick={() => void download()} data-take-guide-file><Download size="small" aria-hidden="true" />{say("page.file")}</button>
      </div>
      {fileWhy ? <p className={styles.why} role="alert">{fileWhy}</p> : null}
      <p className={styles.none}>{say("page.none")} <a href={LEAFEN_SITE_START_URL} target="_blank" rel="noreferrer">{say("page.install")}</a></p>
    </div>
  );
}
