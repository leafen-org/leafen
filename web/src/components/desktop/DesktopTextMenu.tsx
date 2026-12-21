import { Fragment, useRef, useState, type MouseEvent as ReactMouseEvent } from "react";
import { createRoot, type Root } from "react-dom/client";
import { i18next } from "@/i18n";
import rowMenu from "@/components/RowMenu.module.css";
import { copyImage, imageCopyNotice, imagePng } from "@/lib/copyImage";
import { copyText } from "@/lib/copyText";
import type { TextMenuPress } from "@/lib/desktopTextMenu";
import { packagedWithoutMenuBar } from "@/lib/desktopMenuCommands";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { menuKeyHint } from "@/lib/menuKeyHint";
import { ownLinkInApp } from "@/lib/pageLinks";
import { placeAround, placeAtPoint, popoverPlacementStyle, usePopoverPlacement } from "@/lib/popoverPlacement";
import { appToastStack } from "@/lib/productToast";
import { serverUrl } from "@/lib/serverOrigin";
import styles from "./DesktopTextMenu.module.css";

/**
 * A word's spelling (desktop/text_menu_*.go); on Windows also whether the computer's dictionary takes
 * the word ("사전에 추가") and whether there is anything to paste.
 */
type Spelling = { checking: boolean; misspelt: boolean; guesses: string[]; learnable?: boolean; paste?: boolean };
type Line = { key: string; label: string; hint?: string; run: () => void };

let host: HTMLDivElement | null = null;
let root: Root | null = null;
let opened = 0;

async function call<T>(name: string, ...args: unknown[]): Promise<T | undefined> {
  try {
    const { Call } = await import("@wailsio/runtime");
    return await Call.ByName(name, ...args) as T;
  } catch {
    return undefined;
  }
}

/**
 * Opens the menu for a right press (lib/desktopTextMenu.ts), once the app has
 * said how the word pressed is spelt; with nothing to offer none opens.
 */
export function showDesktopTextMenu(press: TextMenuPress): void {
  if (!host || !host.isConnected) {
    host = document.createElement("div");
    host.dataset.desktopTextMenuHost = "";
    host.dataset.reactAriaTopLayer = "";
    document.body.append(host);
    root = createRoot(host);
  }
  const shown = ++opened;
  root?.render(null);
  const caret = press.selection ? null : press.caretWord;
  const word = press.editable && oneWord(press.selection) ? press.selection.trim() : caret?.text ?? "";
  // The word where it stands in its text, whose language the Mac tells from all of it.
  const lead = press.selection.length - press.selection.trimStart().length;
  const text = caret ? caret.context : word && press.context ? press.context.text : "";
  const at = caret ? caret.at : word && press.context ? press.context.at + lead : 0;
  const asked = press.editable ? call<Spelling>("main.TextMenu.Spelling", text, at, word.length) : Promise.resolve(undefined);
  void asked.then((spelling) => {
    if (shown !== opened) return;
    // A misspelt word the caret stood in is chosen for the menu (Windows).
    const menuPress = caret && spelling?.misspelt ? caret.choose() : press;
    const sections = menuSections(menuPress, spelling ?? { checking: true, misspelt: false, guesses: [] }, word);
    if (!sections.length) return;
    const close = () => {
      if (shown === opened) root?.render(null);
    };
    root?.render(<DesktopTextMenu key={shown} press={menuPress} sections={sections} onClose={close} />);
  });
}

function oneWord(text: string): boolean {
  const word = text.trim();
  return word.length > 0 && !/\s/u.test(word);
}

// The words the app's own short menu says (desktop/text_menu_darwin.m), from the same catalog.
const say = (key: string, values?: Record<string, string>) => i18next.t(`desktopShell:${key}`, values);

/** Opens an address with the computer's browser: one of the app's pages signed in as this page is (lib/newWindowRequests.ts). */
const openInBrowser = (address: string) => void window.open(address, "_blank", "noopener");

/** The page's choice back where the press left it, then the app's edit there. */
function edit(press: TextMenuPress, action: "cut" | "copy" | "paste" | "spelling") {
  press.restore();
  void call("main.TextMenu.Edit", action);
}

/** Puts words over the chosen ones as typing does, so the editor and the web view's spelling both see it. */
function typeOver(press: TextMenuPress, text: string) {
  press.restore();
  document.execCommand("insertText", false, text);
}

/**
 * The picture pressed on the clipboard, started at the press (lib/copyImage.ts).
 * A copy that worked says nothing; one that failed is said as its image block's is, or the
 * clipboard would keep what it had with no word of it.
 */
function copyPressedImage(src: string) {
  void copyImage(imagePng(src)).then((copied) => {
    if (!copied) appToastStack()?.notify(imageCopyNotice(false));
  });
}

/**
 * Its sections, each after a line: the corrections of a misspelt word;
 * "사전에 추가" and "맞춤법 검사 비활성화"; a link's lines — one to the
 * server's own pages opens in the browser signed in, and its address is the
 * server's — and mail's "이메일 주소 복사"; an image's; "잘라내기 ⌘X",
 * "복사 ⌘C", "붙여넣기 ⌘V" as the press allows them; the chosen words'
 * "'〈낱말〉' 검색" (one word) and "Google로 검색"; "맞춤법 검사 활성화" in
 * text one types while spelling isn't checked.
 */
function menuSections(press: TextMenuPress, spelling: Spelling, word: string): Line[][] {
  const misspelt = press.editable && spelling.checking && spelling.misspelt && word !== "";
  const chosen = press.selection.trim();
  const sections: Line[][] = [
    misspelt ? spelling.guesses.map((guess) => ({ key: `guess:${guess}`, label: guess, run: () => typeOver(press, guess) })) : [],
    misspelt ? [
      ...(spelling.learnable !== false ? [{ key: "learn", label: say("text.addToDictionary"),
        run: () => { void call("main.TextMenu.Learn", word).then(() => typeOver(press, word)); } }] : []),
      { key: "disable", label: say("text.disableSpellCheck"), run: () => edit(press, "spelling") },
    ] : [],
  ];
  if (press.link) {
    const { href, text } = press.link;
    const own = ownLinkInApp(href);
    sections.push([
      { key: "browser", label: say("text.openLinkInBrowser"), run: () => openInBrowser(own ? own.href : href) },
      href.startsWith("mailto:")
        ? { key: "email", label: say("text.copyEmail"), run: () => void copyText(text || decodeURIComponent(href.slice("mailto:".length))) }
        : { key: "link", label: say("text.copyLink"), run: () => void copyText(own ? serverUrl(`${own.pathname}${own.search}${own.hash}`) : href) },
    ]);
  }
  if (press.image) {
    const src = press.image;
    sections.push([
      { key: "image", label: say("text.copyImage"), run: () => copyPressedImage(src) },
      { key: "imageAddress", label: say("text.copyImageAddress"), run: () => void copyText(src) },
    ]);
  }
  // Windows and Linux name the keys Ctrl+ (menuKeyHint), and offer "붙여넣기" only
  // with something to paste, and no look-up.
  const windows = packagedWithoutMenuBar();
  const key = (letter: string) => menuKeyHint(`⌘${letter}`);
  const pasting = press.editable && spelling.paste !== false;
  if (press.selection.length || pasting) {
    sections.push([
      ...(press.editable && press.selection.length ? [{ key: "cut", label: say("menu.edit.cut"), hint: key("X"), run: () => edit(press, "cut") }] : []),
      ...(press.selection.length ? [{ key: "copy", label: say("menu.edit.copy"), hint: key("C"), run: () => edit(press, "copy") }] : []),
      ...(pasting ? [{ key: "paste", label: say("menu.edit.paste"), hint: key("V"), run: () => requestAnimationFrame(() => edit(press, "paste")) }] : []),
    ]);
  }
  if (chosen) {
    const box = press.selectionRect;
    sections.push([
      ...(oneWord(chosen) && !windows ? [{ key: "lookUp", label: say("text.lookUp", { text: chosen }), run: () => {
        press.restore();
        void call("main.TextMenu.LookUp", chosen, box?.left ?? press.x, (box?.bottom ?? press.y) - press.fontSize * 0.25, press.fontSize);
      } }] : []),
      { key: "google", label: say("text.searchWithGoogle"), run: () => openInBrowser(`https://www.google.com/search?q=${encodeURIComponent(chosen)}`) },
    ]);
  }
  if (press.editable && !spelling.checking) {
    sections.push([{ key: "enable", label: say("text.enableSpellCheck"), run: () => edit(press, "spelling") }]);
  }
  return sections.filter((lines) => lines.length > 0);
}

/**
 * The menu: a popup menu 4px under the chosen words, from their start, or at
 * the press with none chosen — on Windows and Linux always at the press, as
 * their menus open; its sections apart by a line, no line lit until pointed at or
 * stepped to. Its lines take no focus, so the choice and the
 * caret stay in the page; ↑ ↓ step, Enter acts, Escape or a press beside it
 * closes it.
 */
function DesktopTextMenu({ press, sections, onClose }: { press: TextMenuPress; sections: Line[][]; onClose(): void }) {
  const menuRef = useRef<HTMLDivElement>(null);
  const lines = sections.flat();
  const [lit, setLit] = useState(-1);
  const choose = (line: Line) => {
    onClose();
    line.run();
  };
  const place = usePopoverPlacement(menuRef, (size, viewport) => press.selectionRect && !packagedWithoutMenuBar()
    ? placeAround(press.selectionRect, size, viewport, { gap: 4, prefer: "below", align: "start" })
    : placeAtPoint({ x: press.x, y: press.y }, size, viewport), [press], undefined, {
    kind: "menu", restoreFocus: false, onEscape: () => { onClose(); press.restore(); },
    onOutsidePress: onClose,
    onCaretKeyDown: (event) => {
      if (event.key === "ArrowDown" || event.key === "ArrowUp") {
        event.preventDefault();
        event.stopPropagation();
        const step = event.key === "ArrowDown" ? 1 : -1;
        setLit((now) => (now < 0 ? (step > 0 ? 0 : lines.length - 1) : (now + step + lines.length) % lines.length));
      } else if (fieldEnter(event) && lit >= 0 && lines[lit]) {
        event.preventDefault();
        event.stopPropagation();
        choose(lines[lit]);
      }
    },
  });
  const keep = (event: ReactMouseEvent) => event.preventDefault();
  let index = 0;
  return (
    <div ref={menuRef} role="menu" aria-label={say("text.menu")} className={`${rowMenu.menu} ${rowMenu.contextMenu} ${styles.textMenu}`}
      style={popoverPlacementStyle(place)} data-desktop-text-menu onMouseDown={keep} onContextMenu={keep}
      onMouseLeave={() => setLit(-1)}>
      {sections.map((section, at) => (
        <Fragment key={section[0].key}>
          {at > 0 ? <div className={rowMenu.divider} role="separator" /> : null}
          {section.map((line) => {
            const mine = index++;
            return (
              <button key={line.key} type="button" role="menuitem" tabIndex={-1} className={`${rowMenu.item} ${styles.menuRow}`}
                data-text-menu-line={line.key} data-lit={mine === lit ? "true" : undefined}
                onMouseMove={() => setLit(mine)} onClick={() => choose(line)}>
                <span className={styles.label}>{line.label}</span>
                {line.hint ? <span className={rowMenu.itemHint}>{line.hint}</span> : null}
              </button>
            );
          })}
        </Fragment>
      ))}
    </div>
  );
}
