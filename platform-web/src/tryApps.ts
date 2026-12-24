// The page of the tries (/a/_platform/try/), on a server started to try apps
// alone (internal/platform try.go; `leafen serve --try-apps`): the apps' clock
// put ahead, with what ran on the way; the mail, pushes and notices that would
// have gone, as they would read; and each app as someone with no account opens
// it. `leafen app try` does the same in a terminal. Its words are in Korean and
// English alone, as what whoever makes apps reads: it is no one else's page,
// and no other server has it.
import { fetchSignedIn } from "@leafen/shared-web/signedInRequests";
import type { Session } from "@leafen/shared-web/authWire.generated";
import { element, failureLine, refusalOf } from "./parts";
import "./tryApps.css";

type Run = { n: number; at: string; app: string; action: string; by: string; for: string; which?: string; due?: string; try?: number; tookMs: number; printed?: string; on?: boolean; error?: string };
type Wait = { app: string; action: string; by: string; which?: string; at: string; try?: number; error?: string; for?: string };
type Clock = { now: string; aheadMs: number };
type Stands = Clock & { apps: { slug: string; name: string; version: string; runs: boolean; byAddress: boolean; takesGuests: boolean }[]; waits: Wait[] };
type Moved = Clock & { to: string; more: boolean; ran: Run[]; waits: Wait[] };
type Sent = { id: string; kind: "mail" | "push" | "notice"; at: string; app?: string; to?: string; person?: string; language?: string; title: string; text: string;
  links?: { label: string; url: string; button?: boolean }[]; files?: { name: string; type: string; size: number; text?: string }[]; page?: string };

const english = {
  title: "Try apps", clock: "The apps’ time", isNow: "the same as now", ahead: "ahead by", hour: "1 hour", day: "1 day", week: "1 week", month: "30 days", to: "Go to this time",
  moving: "Going there. What comes due on the way runs…", moved: "What ran", none: "Nothing ran.", waits: "What comes next", nothingWaits: "Nothing waits.",
  only: "It only goes ahead. The login, the pages and the rest of the server keep the real time.",
  sent: "Mail and notices", sentNone: "Nothing was sent. What an app sends is kept here and goes nowhere.", mail: "Mail", push: "Push", notice: "Notice", for: "To", language: "Language",
  files: "Files", leads: "The button opens", words: "As words alone", look: "Look again", guests: "With no account", open: "Open as someone new",
  guestsNote: "Each press is another visitor, who isn’t logged in. They come in as anyone from outside does.", closed: "Its address isn’t open to people without an account. Open a link it made instead.",
  elsewhere: "Open the app’s address in a private window.", asGuest: "Open with no account", failed: "It failed", again: "Again", try: "try",
  by: { person: "a person", agent: "an agent", guest: "no account", schedule: "schedule", job: "later", hook: "webhook", event: "event", endpoint: "endpoint", caller: "another app", room: "room",
    longRunning: "kept running" } as Record<string, string>,
  whose: { app: "the app’s own", guest: "no account", "each person": "each person" } as Record<string, string>,
};
const korean: typeof english = {
  title: "앱 테스트", clock: "앱의 시각", isNow: "지금과 같음", ahead: "앞당긴 만큼", hour: "1시간", day: "하루", week: "일주일", month: "30일", to: "이때로 가기",
  moving: "그때로 가는 중입니다. 그 사이 때가 된 일을 돌립니다…", moved: "돈 일", none: "돈 일이 없습니다.", waits: "다음에 할 일", nothingWaits: "기다리는 일이 없습니다.",
  only: "앞으로만 갑니다. 로그인과 페이지, 서버의 다른 것은 실제 시각 그대로입니다.",
  sent: "메일과 알림", sentNone: "보낸 것이 없습니다. 앱이 보낸 것은 밖으로 나가지 않고 여기에 모입니다.", mail: "메일", push: "푸시", notice: "알림", for: "받는 사람", language: "언어",
  files: "파일", leads: "단추가 여는 곳", words: "글자로만 보기", look: "다시 보기", guests: "계정 없이 들어가 보기", open: "새 사람으로 열기",
  guestsNote: "누를 때마다 로그인하지 않은 다른 사람이 됩니다. 바깥에서 오는 사람과 같은 길로 들어갑니다.", closed: "주소만으로는 계정 없는 사람이 들어올 수 없는 앱입니다. 앱이 만든 링크를 여세요.",
  elsewhere: "시크릿 창에서 앱의 주소를 여세요.", asGuest: "계정 없이 열기", failed: "실패했습니다", again: "다시", try: "시도",
  by: { person: "사람", agent: "에이전트", guest: "계정 없는 사람", schedule: "정한 시각", job: "나중에", hook: "웹훅", event: "바뀐 소식", endpoint: "바깥 프로그램", caller: "다른 앱", room: "방",
    longRunning: "계속 도는 일" },
  whose: { app: "앱 자신", guest: "계정 없는 사람", "each person": "사람마다" },
};

const api = "/a/_platform/try/api";

/** Draws the page for the server's administrator. */
export function openTries(place: HTMLElement, session: Session, language: string): void {
  const word = language.startsWith("ko") ? korean : english;
  document.title = `${word.title} | Leafen`;
  document.documentElement.toggleAttribute("data-tries", true);
  const ask = async <T>(path: string, body?: object): Promise<T> => {
    const response = await fetchSignedIn(api + path, body ? { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) } : {}, session);
    if (!response.ok) throw await refusalOf(response);
    return (await response.json()) as T;
  };
  const when = (at: string) => new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" }).format(new Date(at));
  const button = (label: string, press: () => void) => {
    const made = element("button", label);
    made.type = "button";
    made.addEventListener("click", press);
    return made;
  };

  const clock = element("p", undefined, "now"), ran = element("div"), waits = element("div"), sent = element("div", undefined, "sent-list"), one = element("div", undefined, "sent-one"), guests = element("div");
  const picked = element("input");
  picked.type = "datetime-local";
  picked.setAttribute("aria-label", word.clock);

  const line = (run: { at: string; app: string; action: string; by: string; which?: string; try?: number; printed?: string; error?: string; for?: string }) => {
    const made = element("li");
    const said = [
      (word.by[run.by] ?? run.by) + (run.which ? ` ${run.which}` : ""),
      run.for ? word.whose[run.for] ?? run.for : "",
      run.try && run.try > 1 ? `${word.try} ${run.try}` : "",
    ];
    made.append(element("time", when(run.at)), element("b", `${run.app} · ${run.action}`),
      element("span", said.filter(Boolean).join(" · "), "muted"));
    if (run.printed) made.append(element("pre", run.printed));
    if (run.error) made.append(element("span", run.error, "problem"));
    return made;
  };
  const list = (into: HTMLElement, title: string, lines: Parameters<typeof line>[0][], none: string) => {
    const made = element("ul", undefined, "runs");
    made.append(...lines.map(line));
    into.replaceChildren(element("h3", title), lines.length > 0 ? made : element("p", none, "muted"));
  };
  const sayClock = (said: Clock) => {
    const days = said.aheadMs / 86_400_000;
    const much = new Intl.NumberFormat(language, { style: "unit", unit: days >= 1 ? "day" : "minute", unitDisplay: "long", maximumFractionDigits: 1 });
    const ahead = said.aheadMs < 1000 ? word.isNow : `${word.ahead} ${much.format(days >= 1 ? days : days * 1440)}`;
    clock.textContent = `${when(said.now)} (${ahead})`;
    const local = new Date(said.now);
    picked.value = new Date(local.getTime() - local.getTimezoneOffset() * 60_000).toISOString().slice(0, 16);
    dispatchEvent(new Event("leafen-tries-moved"));
  };

  const presses: HTMLButtonElement[] = [];
  const move = async (asked: { to?: string; ahead?: string }) => {
    for (const each of presses) each.disabled = true;
    ran.replaceChildren(element("p", word.moving, "muted"));
    const all: Run[] = [];
    try {
      for (let next: { to?: string; ahead?: string } | null = asked; next;) {
        const said: Moved = await ask<Moved>("/time", next);
        all.push(...said.ran);
        sayClock(said);
        list(ran, word.moved, all, word.none);
        list(waits, word.waits, said.waits, word.nothingWaits);
        next = said.more ? { to: said.to } : null;
      }
      await showSent();
    } catch (failed) {
      ran.replaceChildren(failureLine(failed instanceof Error ? failed.message : word.failed));
    } finally {
      for (const each of presses) each.disabled = false;
    }
  };

  const showOne = async (id: string) => {
    const { sent: thing } = await ask<{ sent: Sent }>(`/sent/${encodeURIComponent(id)}`);
    const facts = element("dl");
    const fact = (name: string, said: string | Node) => {
      const value = element("dd");
      value.append(said);
      facts.append(element("dt", name), value);
    };
    fact(word.for, [thing.person, thing.to].filter(Boolean).join(" · "));
    if (thing.language) fact(word.language, `${new Intl.DisplayNames(language, { type: "language" }).of(thing.language) ?? ""} (${thing.language})`);
    for (const link of (thing.links ?? []).filter((each) => each.url && (each.button || thing.kind !== "mail"))) {
      const leads = element("a", link.url);
      leads.href = link.url;
      leads.target = "_blank";
      const both = element("span");
      both.append(leads);
      const outside = asSomeoneNew(link.url);
      if (outside && thing.kind === "mail" && !thing.person) {
        const guest = element("a", word.asGuest, "as-guest");
        guest.href = outside;
        guest.target = "_blank";
        both.append(guest);
      }
      fact(word.leads, both);
    }
    for (const file of thing.files ?? []) fact(word.files, `${file.name} (${file.type}, ${file.size} B)`);
    one.replaceChildren(element("h3", thing.title), facts);
    if (thing.page) {
      // As a mail program shows it: nothing of it runs, and a press on what it links to opens a tab.
      const page = element("iframe");
      page.setAttribute("sandbox", "allow-popups allow-popups-to-escape-sandbox");
      page.title = thing.title;
      page.srcdoc = thing.page.replace("<head>", '<head><base target="_blank">');
      one.append(page);
      const words = element("details");
      words.append(element("summary", word.words), element("pre", thing.text));
      one.append(words);
    } else {
      one.append(element("pre", thing.text));
    }
    for (const file of (thing.files ?? []).filter((each) => each.text)) one.append(element("pre", file.text));
  };
  const showSent = async () => {
    const { sent: things } = await ask<{ sent: Sent[] }>("/sent");
    if (things.length === 0) {
      sent.replaceChildren(element("p", word.sentNone, "muted"));
      one.replaceChildren();
      return;
    }
    sent.replaceChildren(...things.reverse().map((thing) => {
      const made = button("", () => void showOne(thing.id));
      made.append(element("b", thing.title), element("span", [word[thing.kind], thing.app, thing.person ?? thing.to, when(thing.at)].filter(Boolean).join(" · "), "muted"));
      return made;
    }));
  };

  const start = async () => {
    try {
      const stands = await ask<Stands>("");
      sayClock(stands);
      list(waits, word.waits, stands.waits, word.nothingWaits);
      guests.replaceChildren(...stands.apps.filter((app) => app.takesGuests).map((app) => {
        const row = element("p", undefined, "guest-row");
        row.append(element("b", app.name));
        if (!app.byAddress) row.append(element("span", word.closed, "muted"));
        else if (asSomeoneNew(`/a/${app.slug}/`)) row.append(button(word.open, () => window.open(asSomeoneNew(`/a/${app.slug}/`), "_blank", "noopener")));
        else row.append(element("span", word.elsewhere, "muted"));
        return row;
      }));
      await showSent();
    } catch (failed) {
      place.replaceChildren(failureLine(failed instanceof Error ? failed.message : word.failed, { label: word.again, run: () => openTries(place, session, language) }));
    }
  };

  const acts = element("div", undefined, "try-acts");
  for (const [label, ahead] of [[word.hour, "1h"], [word.day, "24h"], [word.week, "168h"], [word.month, "720h"]] as const) presses.push(button(`+ ${label}`, () => void move({ ahead })));
  presses.push(button(word.to, () => { if (picked.value) void move({ to: new Date(picked.value).toISOString() }); }));
  acts.append(...presses.slice(0, 4), picked, ...presses.slice(4));
  const page = element("div", undefined, "tries");
  const part = (title: string, ...inside: Node[]) => {
    const made = element("section");
    made.append(element("h2", title), ...inside);
    return made;
  };
  const both = element("div", undefined, "sent-both");
  both.append(sent, one);
  page.append(element("h1", word.title), part(word.clock, clock, acts, element("p", word.only, "muted"), ran, waits),
    part(word.sent, button(word.look, () => void showSent()), both), part(word.guests, element("p", word.guestsNote, "muted"), guests));
  place.replaceChildren(page);
  void start();
}

/**
 * An address of this server as someone who isn't logged in here opens it: this
 * computer under another name, whose storage the browser keeps apart, a new
 * one each time; "" for a server that isn't on this computer.
 */
function asSomeoneNew(address: string): string {
  const url = new URL(address, window.location.href);
  if (url.host !== window.location.host || !/^(127\.0\.0\.1|localhost|[a-z0-9-]+\.localhost)$/u.test(url.hostname)) return "";
  url.hostname = `guest-${Date.now().toString(36)}.localhost`;
  return url.href;
}
