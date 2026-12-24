// What a new file starts from, over a kind's list: a strip with the blank file
// and the templates used last, opened out into the gallery of them all by
// category — at an address of its own (?ftv=1), so the drive's New menu opens
// it and Back closes it.
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowLeftIcon, CaretDownIcon, CaretUpIcon, MoreVerticalIcon, PlusIcon } from "@leafen/shared-web/icons";
import { spokenBundle, t, type MessageKey } from "./i18n";
import { kindInfo, type HomeKind } from "./kinds";
import { OrganizationTemplates, useOrganizationGallery } from "./OrganizationTemplates";
import type { OrganizationTemplate } from "./organization";
import { recentFirst, templatesOf, type Category, type Template } from "./templates";

const categories: { category: Category; label: MessageKey }[] = [
  { category: "work", label: "gallery.work" },
  { category: "personal", label: "gallery.personal" },
  { category: "letters", label: "gallery.letters" },
  { category: "resume", label: "gallery.resume" },
  { category: "education", label: "gallery.education" },
];

const opened = () => new URLSearchParams(window.location.search).get("ftv") === "1";

/** Whether the gallery is open, kept in the page's address. */
export function useGallery(): [boolean, (open: boolean) => void] {
  const [open, setOpen] = useState(opened);
  useEffect(() => {
    const moved = () => setOpen(opened());
    window.addEventListener("popstate", moved);
    return () => window.removeEventListener("popstate", moved);
  }, []);
  return [open, (next) => {
    if (next === opened()) return;
    window.history.pushState(null, "", next ? `${window.location.pathname}?ftv=1` : window.location.pathname);
    setOpen(next);
    // The home scrolls in its own box (styles.css): opened from the button that floats over its foot, the gallery starts at its top.
    document.querySelector(".home")?.scrollTo(0, 0);
  }];
}

/**
 * The strip's cards: each as wide as the window makes it — a document's page 118, 133 or 144, a sheet's or a slide's
 * 152, 164 or 171, a step up at 1100 and 1400 —, 19 apart, and as many of them as fit whole in the column, the rest
 * left out, never more than the blank and the templates beside it.
 */
function useStrip(kind: HomeKind): [React.RefObject<HTMLDivElement | null>, number, number] {
  const strip = useRef<HTMLDivElement>(null);
  const most = kindInfo[kind].beside + 1;
  const [fit, setFit] = useState({ width: 0, count: most });
  useLayoutEffect(() => {
    const at = strip.current;
    if (!at) return;
    const phone = window.matchMedia("(max-width: 760px) and (pointer: coarse)");
    const measure = () => {
      // A phone's strip scrolls with all of them (styles.css).
      if (phone.matches) return setFit((now) => (now.width === 0 && now.count === most ? now : { width: 0, count: most }));
      const window_ = window.innerWidth;
      const step = window_ >= 1400 ? 2 : window_ >= 1100 ? 1 : 0;
      const width = (kindInfo[kind].tall > 1 ? [118, 133, 144] : [152, 164, 171])[step];
      const count = Math.max(1, Math.min(most, Math.floor((at.clientWidth + 19) / (width + 19))));
      setFit((now) => (now.width === width && now.count === count ? now : { width, count }));
    };
    measure();
    // The column steps by its slots and the cards by the window: either may change alone.
    const resize = new ResizeObserver(measure);
    resize.observe(at);
    window.addEventListener("resize", measure);
    return () => (resize.disconnect(), window.removeEventListener("resize", measure));
  }, [kind, most]);
  return [strip, fit.width, fit.count];
}

/** A document's page in the strip leaves out a little of its foot, which the gallery shows. */
const stripTall = (kind: HomeKind) => (kindInfo[kind].tall > 1 ? 183 / 144 : kindInfo[kind].tall);

function Card({ template, tall, disabled, onStart }: { template: Template; tall: number; disabled?: string; onStart: (template: Template) => void }) {
  return (
    <button className="start-card" disabled={Boolean(disabled)} title={disabled ?? template.name} onClick={() => onStart(template)}>
      <span className="start-page" style={{ aspectRatio: String(1 / tall) }}>
        <img src={template.picture} alt="" loading="lazy" draggable={false} />
      </span>
      <span className="start-name">{template.name}</span>
    </button>
  );
}

export function Start({ kind, language, disabled, bare, onBlank, onStart, onHide, onGallery }: {
  kind: HomeKind;
  language: string;
  /** Why no new file can be started, where it can't. */
  disabled?: string;
  /**
   * The templates put away: its title and the blank file alone on the page's ground, where the strip was and as
   * high, with no way to the gallery; the settings bring the strip back.
   */
  bare?: boolean;
  onBlank: () => void;
  onStart: (template: Template) => void;
  onHide: (event: React.MouseEvent) => void;
  onGallery: () => void;
}) {
  const info = kindInfo[kind];
  const templates = useMemo(() => recentFirst(kind, templatesOf(kind, language)), [kind, language, spokenBundle()]); // eslint-disable-line react-hooks/exhaustive-deps
  const [strip, width, count] = useStrip(kind);
  return (
    <section className={`start${bare ? " bare" : ""}`}>
      <div className="start-inner">
        <div className="start-bar">
          <h2>{t(info.start)}</h2>
          {!bare && (
            <>
              <span className="head-gap" />
              <button className="start-gallery" onClick={onGallery}>{t("gallery.title")}<span aria-hidden><CaretUpIcon size={12} /><CaretDownIcon size={12} /></span></button>
              <span className="start-rule" />
              <button className="round" aria-label={t("home.more")} title={t("home.more")} onClick={onHide}><MoreVerticalIcon size={24} /></button>
            </>
          )}
        </div>
        <div ref={strip} className="start-strip" data-kind={kind} style={{ gridTemplateColumns: width ? `repeat(${count}, ${width}px)` : undefined }}>
          <button className="start-card" disabled={Boolean(disabled)} title={disabled} aria-label={bare ? t(info.blank) : undefined} onClick={onBlank}>
            <span className="start-page blank" style={{ aspectRatio: String(1 / stripTall(kind)) }}><PlusIcon size={56} /></span>
            <span className="start-name" aria-hidden={bare || undefined}>{t(info.blank)}</span>
          </button>
          {!bare && templates.slice(0, count - 1).map((template) => <Card key={template.id} template={template} tall={stripTall(kind)} disabled={disabled} onStart={onStart} />)}
        </div>
      </div>
    </section>
  );
}

/** Where this browser keeps the gallery's tab chosen last. */
const tabKept = "leafen:office:gallery-tab";

export function Gallery({ kind, language, disabled, onStart, onOwn, onClose }: {
  kind: HomeKind;
  language: string;
  disabled?: string;
  onStart: (template: Template) => void;
  /** Starts a file from one of the organization's own. */
  onOwn: (template: OrganizationTemplate) => void;
  onClose: () => void;
}) {
  const templates = useMemo(() => templatesOf(kind, language), [kind, language, spokenBundle()]); // eslint-disable-line react-hooks/exhaustive-deps
  const [own, reload] = useOrganizationGallery(kind);
  // It opens on the organization's templates where it has them on, even none yet, then on the tab chosen last.
  const [chosen, setChosen] = useState(() => new URLSearchParams(window.location.search).get("tab") ?? window.localStorage.getItem(tabKept) ?? "own");
  const choose = (next: "own" | "general") => (setChosen(next), window.localStorage.setItem(tabKept, next));
  const tab = own?.enabled && chosen !== "general" ? "own" : "general";
  return (
    <section className="gallery">
      <header className="gallery-head">
        <button className="round" aria-label={t("gallery.back")} title={t("gallery.back")} onClick={onClose}><ArrowLeftIcon size={24} /></button>
        <h1>{t("gallery.title")}</h1>
      </header>
      {own?.enabled && (
        <div className="gallery-tabs" role="tablist">
          <button role="tab" aria-selected={tab === "own"} className={tab === "own" ? "chosen" : ""} onClick={() => choose("own")}>{own.organizationName || t("gallery.organization")}</button>
          <button role="tab" aria-selected={tab === "general"} className={tab === "general" ? "chosen" : ""} onClick={() => choose("general")}>{t("gallery.general")}</button>
        </div>
      )}
      <div className="start-inner">
        {tab === "own" && own && <OrganizationTemplates kind={kind} language={language} gallery={own} disabled={disabled} reload={reload} onStart={onOwn} />}
        {tab === "general" && categories.filter(({ category }) => templates.some((one) => one.category === category)).map(({ category, label }) => (
          <section key={category}>
            <h2>{t(label)}</h2>
            <div className="gallery-cards">
              {templates.filter((one) => one.category === category).map((template) => <Card key={template.id} template={template} tall={kindInfo[kind].tall} disabled={disabled} onStart={onStart} />)}
            </div>
          </section>
        ))}
      </div>
    </section>
  );
}
