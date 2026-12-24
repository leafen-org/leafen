// The console's data protection: the rules with what each does, whether it runs
// and how many files it finds something in, the rules to start from, and the
// organization's own detectors.
import { useCallback, useEffect, useState } from "react";
import { endOf } from "@leafen/shared-web/readingSides";
import { Dialog } from "../../dialogs/Dialog";
import { formatWhen } from "../../format";
import { formatNumber, t } from "../../i18n";
import { Icon } from "../../icons";
import { Menu } from "../../Menu";
import { ConsoleLink, Crumbs } from "../parts";
import { failed, type ScreenProps } from "../useAdmin";
import "./protection.css";
import { protectionApi, type Rule } from "./protectionApi";
import { actionName, severities } from "./protectionWords";
import { ruleTemplates } from "./templates";

export function ProtectionRules({ notify, open }: ScreenProps) {
  const [rules, setRules] = useState<Rule[] | null>(null);
  const [menu, setMenu] = useState<{ rule: Rule; end: number; y: number } | null>(null);
  const [removing, setRemoving] = useState<Rule | null>(null);
  const [picking, setPicking] = useState(false);
  const load = useCallback(() => void protectionApi.rules().then((answer) => setRules(answer.rules), failed(notify)), []);
  useEffect(load, [load]);
  // While the files are looked at again, what is found goes on changing.
  const scanning = rules?.some((rule) => rule.scanning);
  useEffect(() => {
    if (!scanning) return;
    const again = window.setInterval(load, 3000);
    return () => window.clearInterval(again);
  }, [scanning, load]);
  const path = (rule: Rule) => `dataprotection/rules/${encodeURIComponent(rule.id)}`;
  const run = (work: Promise<unknown>, said: string) => void work.then(() => (notify(said), load()), failed(notify));
  return (
    <>
      <Crumbs steps={[{ name: t("admin.nav.security") }, { name: t("dlp.title") }]} />
      <div className="ac-page">
        <section className="ac-box ac-list">
          <header className="ac-list-head">
            <h2>{t("dlp.rules")}</h2>
            <button className="ac-link" onClick={() => open("dataprotection/rules/new")}>{t("dlp.addRule")}</button>
            <button className="ac-link" onClick={() => setPicking(true)}>{t("dlp.fromTemplate")}</button>
            <ConsoleLink path="dataprotection/detectors">{t("dlp.manageDetectors")}</ConsoleLink>
          </header>
          <p className="ac-hint"><Icon name="info" size={18} /><span>{t("dlp.intro")} <ConsoleLink path="reporting/audit/rules">{t("dlp.seeLog")}</ConsoleLink></span></p>
          <div className="ac-wide">
            <table className="ac-table">
              <thead><tr><th>{t("admin.thingName")}</th><th>{t("dlp.actionFor")}</th><th>{t("dlp.severityName")}</th><th>{t("dlp.state")}</th><th className="number">{t("dlp.found")}</th><th>{t("dlp.changed")}</th><th /></tr></thead>
              <tbody>
                {rules?.length === 0 && <tr><td colSpan={7} className="muted">{t("dlp.none")}</td></tr>}
                {rules?.map((rule) => (
                  <tr key={rule.id} className={`ac-opens${rule.state === "INACTIVE" ? " muted" : ""}`} onClick={() => open(path(rule))}>
                    <td><ConsoleLink path={path(rule)}>{rule.displayName}</ConsoleLink></td>
                    <td>{actionName(rule)}</td>
                    <td>{t(severities[rule.severity])}</td>
                    <td>{rule.state === "INACTIVE" ? t("dlp.inactive") : rule.scanning ? t("dlp.scanning") : t("dlp.active")}</td>
                    <td className="number">{rule.state === "ACTIVE" ? formatNumber(rule.matchedFiles) : ""}</td>
                    <td>{formatWhen(rule.updateTime)}</td>
                    <td className="ac-row-acts" onClick={(event) => event.stopPropagation()}>
                      <button className="icon-button small" aria-haspopup="menu" aria-label={t("admin.moreFor", { name: rule.displayName })} onClick={(event) => {
                        const at = event.currentTarget.getBoundingClientRect();
                        setMenu({ rule, end: endOf(at), y: at.bottom });
                      }}><Icon name="more" size={18} /></button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </section>
      </div>
      {menu && <Menu end={menu.end} y={menu.y} onClose={() => setMenu(null)} label={t("admin.moreFor", { name: menu.rule.displayName })} items={[
        { label: t("dlp.edit"), icon: "edit", onSelect: () => open(path(menu.rule)) },
        menu.rule.state === "ACTIVE"
          ? { label: t("dlp.turnOff"), icon: "pause", onSelect: () => run(protectionApi.save({ ...menu.rule, state: "INACTIVE" }), t("dlp.turnedOff")) }
          : { label: t("dlp.turnOn"), icon: "play", onSelect: () => run(protectionApi.save({ ...menu.rule, state: "ACTIVE" }), t("dlp.turnedOn")) },
        { label: t("dlp.seeRuleLog"), icon: "list", onSelect: () => open(`reporting/audit/rules?rule=${encodeURIComponent(menu.rule.id)}`) },
        { label: t("admin.delete"), icon: "trash", onSelect: () => setRemoving(menu.rule) },
      ]} />}
      {removing && (
        <Dialog title={t("dlp.remove")} onClose={() => setRemoving(null)} actions={
          <>
            <button className="text-button" onClick={() => setRemoving(null)}>{t("admin.cancel")}</button>
            <button className="text-button danger" onClick={() => (setRemoving(null), run(protectionApi.remove(removing.id), t("dlp.removed")))}>{t("admin.delete")}</button>
          </>
        }>
          <p>{t("dlp.confirm", { name: removing.displayName })}</p>
        </Dialog>
      )}
      {picking && (
        <Dialog title={t("dlp.fromTemplate")} onClose={() => setPicking(false)} actions={<button className="text-button" onClick={() => setPicking(false)}>{t("admin.cancel")}</button>}>
          <div className="dlp-templates">
            {ruleTemplates().map((template, at) => (
              <button key={template.title} onClick={() => (setPicking(false), open(`dataprotection/rules/template${at}`))}><strong>{template.title}</strong><span className="muted">{template.body}</span></button>
            ))}
          </div>
        </Dialog>
      )}
    </>
  );
}
