// The workspace's access logs, as Slack's page: its people's sign-ins to
// the server, one line for each device — a program at an address —, under
// the day it first signed in there, the latest first, a hundred to a page
// with Previous and Next. They are the server's records (team.accessLogs
// reads them by its rule); a country is all Leafen knows of an address.
import { useEffect, useState } from "react";

import { callMethod, list, nextCursor } from "./adminCalls";
import { whyWords } from "../FailedLine";
import type { Word } from "../words";
import { AdminHead, type AdminShared } from "./AdminPage";

type Login = { user_id: string; real_name: string; date_first: number; date_last: number; count: number; ip: string; country: string; client: string; device: string };

const CLIENT: Record<string, Word> = { browser: "accessBrowser", android: "accessAndroid", ios: "accessIOS", app: "accessAppPassword" };
const PAGE = "100";

export default function AccessLogs({ t, language }: AdminShared) {
  // The cursors that led to each page read, the first's "".
  const [pages, setPages] = useState<string[]>([""]);
  const [logins, setLogins] = useState<Login[] | null>(null);
  const [next, setNext] = useState("");
  const [why, setWhy] = useState("");
  const cursor = pages[pages.length - 1]!;
  useEffect(() => {
    let alive = true;
    setLogins(null);
    void callMethod("team.accessLogs", cursor ? { count: PAGE, cursor } : { count: PAGE }).then((answer) => {
      if (!alive) return;
      if (!answer.ok) return setWhy(whyWords(t, answer.error));
      setWhy("");
      setLogins(list<Login>(answer, "logins") ?? []);
      setNext(nextCursor(answer));
    });
    return () => {
      alive = false;
    };
  }, [cursor]);
  const day = new Intl.DateTimeFormat(language, { dateStyle: "full" });
  const time = new Intl.DateTimeFormat(language, { timeStyle: "short" });
  const when = new Intl.DateTimeFormat(language, { dateStyle: "medium", timeStyle: "short" });
  // Under the day each device first logged in, that day's latest first: the
  // server gives them by their latest login, so a page is sorted again.
  const days: [string, Login[]][] = [];
  for (const one of [...(logins ?? [])].sort((a, b) => b.date_first - a.date_first)) {
    const heading = day.format(new Date(one.date_first * 1000));
    const last = days[days.length - 1];
    if (last && last[0] === heading) last[1].push(one);
    else days.push([heading, [one]]);
  }
  const what = (one: Login) => {
    const client = CLIENT[one.client] ? t(CLIENT[one.client]!) : one.client;
    return one.device && one.client !== "android" && one.client !== "ios" ? `${client} · ${one.device}` : client;
  };
  return (
    <>
      <AdminHead title={t("accessTitle")} help={t("accessHelp")} />
      {why && <p className="m-failed-line" role="alert">{why}</p>}
      <div className="m-access-logs">
        {days.map(([heading, lines]) => (
          <section key={heading}>
            <h3>{heading}</h3>
            {lines.map((one) => (
              <div key={`${one.user_id} ${one.date_last} ${one.ip} ${one.device}`} className="m-access-line">
                <strong>{one.real_name || one.user_id}</strong>
                <span>{t("accessUsed", { time: time.format(new Date(one.date_first * 1000)), what: what(one) })}</span>
                <span className="m-dim">
                  {one.ip ? t("accessWhere", { ip: one.ip, country: one.country || t("accessNoCountry") }) : t("accessNoIP")}
                  {one.count > 1 && " " + t("accessMore", { count: String(one.count - 1), when: when.format(new Date(one.date_last * 1000)) })}
                </span>
              </div>
            ))}
          </section>
        ))}
        {logins && logins.length === 0 && <p className="m-empty">{t("accessNone")}</p>}
        <div className="m-access-pages">
          <button type="button" className="m-outline" disabled={pages.length < 2} onClick={() => setPages(pages.slice(0, -1))}>{t("accessPrevious")}</button>
          <button type="button" className="m-outline" disabled={!next} onClick={() => setPages([...pages, next])}>{t("accessNext")}</button>
        </div>
      </div>
    </>
  );
}
