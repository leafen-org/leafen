// A rule's condition, put together here: tests joined by AND or OR, each of
// which may be denied, and groups of them inside one another.
import { useState, type ReactNode } from "react";
import { pasteAsValues, typedValues } from "@leafen/shared-web/typedValues";
import { t } from "../../i18n";
import { Icon } from "../../icons";
import type { Expression, Test } from "./protectionApi";
import { asks, fileKinds, freshTest, likelihoods, listsOf, optionsOf, sources, typeName, type Known } from "./protectionWords";

type Change = (expression: Expression) => void;

/** The tests of a group and how they are joined. */
export function ConditionGroup({ group, change, known, off, depth = 0 }: { group: Expression; change: Change; known: Known; off?: () => void; depth?: number }) {
  const parts = group.of ?? [];
  const put = (at: number, next?: Expression) => change({ ...group, of: next ? parts.map((each, index) => (index === at ? next : each)) : parts.filter((_, index) => index !== at) });
  const add = (more: Expression) => change({ ...group, of: [...parts, more] });
  return (
    <div className={`dlp-group${depth ? " inside" : ""}`}>
      {(parts.length > 1 || depth > 0) && (
        <div className="dlp-join">
          <select value={group.op} aria-label={t("dlp.join")} onChange={(event) => change({ ...group, op: event.target.value as "and" | "or" })}>
            <option value="and">{t("dlp.and")}</option>
            <option value="or">{t("dlp.or")}</option>
          </select>
          {off && <button type="button" className="icon-button small" aria-label={t("dlp.removeGroup")} onClick={off}><Icon name="trash" size={18} /></button>}
        </div>
      )}
      {parts.map((each, at) => <Part key={at} part={each} change={(next) => put(at, next)} known={known} off={() => put(at)} depth={depth} />)}
      <div className="dlp-adds">
        <button type="button" className="text-button" onClick={() => add({ test: freshTest() })}>{t("dlp.addCondition")}</button>
        {depth < 3 && <button type="button" className="text-button" onClick={() => add({ op: "or", of: [{ test: freshTest() }] })}>{t("dlp.addGroupOf")}</button>}
      </div>
    </div>
  );
}

/** One part of a group: a test or a group, itself or denied. */
function Part({ part, change, known, off, depth }: { part: Expression; change: Change; known: Known; off: () => void; depth: number }) {
  const denied = part.op === "not";
  const inner = denied ? part.of![0] : part;
  const keep: Change = (next) => change(denied ? { op: "not", of: [next] } : next);
  const not = (
    <label className="ac-choice dlp-not">
      <input type="checkbox" checked={denied} onChange={(event) => change(event.target.checked ? { op: "not", of: [inner] } : inner)} />{t("dlp.not")}
    </label>
  );
  if (!inner.test) return <>{not}<ConditionGroup group={inner} change={keep} known={known} off={off} depth={depth + 1} /></>;
  return <TestCard test={inner.test} change={(test) => keep({ test })} known={known} off={off} not={not} />;
}

function TestCard({ test, change, known, off, not }: { test: Test; change: (test: Test) => void; known: Known; off: () => void; not: ReactNode }) {
  const source = sources.find((each) => each.source === test.source) ?? sources[0];
  const set = (part: Partial<Test>) => change({ ...test, ...part });
  /** Another way to ask starts with nothing looked for. */
  const ask = (to: string, next: string) => change({
    source: to, function: next, values: next === "matches_mime_types" ? [] : [""], minimumMatchCount: 1, minimumUniqueMatchCount: 1, likelihood: next === "matches_dlp_detector" ? "LIKELY" : undefined,
  });
  return (
    <fieldset className="dlp-test" aria-label={t("dlp.condition")}>
      <div className="dlp-test-head">
        <label>{t("dlp.scanWhat")}
          <select value={test.source} onChange={(event) => {
            const to = sources.find((each) => each.source === event.target.value)!;
            if (to.asks.includes(test.function)) set({ source: to.source });
            else ask(to.source, to.asks[0]);
          }}>
            {sources.map((each) => <option key={each.source} value={each.source}>{t(each.label)}</option>)}
          </select>
        </label>
        <label>{t("dlp.scanFor")}
          <select value={test.function} onChange={(event) => ask(test.source, event.target.value)}>
            {source.asks.map((each) => <option key={each} value={each}>{t(asks[each])}</option>)}
          </select>
        </label>
        <button type="button" className="icon-button small" aria-label={t("dlp.removeCondition")} onClick={off}><Icon name="trash" size={18} /></button>
      </div>
      <Wanted test={test} set={set} known={known} />
      {not}
    </fieldset>
  );
}

/** A number typed, from the least there may be to a thousand. */
const within = (typed: string, least: number) => Math.max(least, Math.min(1000, Number(typed) || least));

/** Some words with commas between. */
function Listed({ label, example, values, change }: { label: string; example: string; values: string[]; change: (values: string[]) => void }) {
  const [text, setText] = useState(values.filter(Boolean).join(", "));
  return (
    <label>{label}
      <input value={text} placeholder={example} onChange={(event) => {
        setText(event.target.value);
        change(typedValues(event.target.value));
      }} onPaste={pasteAsValues} />
    </label>
  );
}

/** What a test looks for, by how it asks. */
function Wanted({ test, set, known }: { test: Test; set: (part: Partial<Test>) => void; known: Known }) {
  const expressions = known.detectors.filter((each) => each.regularExpression);
  const pick = (label: string, options: { value: string; name: string }[]) => (
    <label>{label}
      <select value={test.values[0] ?? ""} onChange={(event) => set({ values: [event.target.value] })}>
        <option value="" disabled>{t("dlp.choose")}</option>
        {options.map((each) => <option key={each.value} value={each.value}>{each.name}</option>)}
      </select>
    </label>
  );
  const count = (label: string, key: "minimumMatchCount" | "minimumUniqueMatchCount") => (
    <label>{label}<input type="number" min={1} max={1000} value={test[key] ?? 1} onChange={(event) => set({ [key]: within(event.target.value, 1) })} /></label>
  );
  const near = expressions.length > 0 && (
    <div className="dlp-near">
      <label className="ac-choice">
        <input type="checkbox" checked={Boolean(test.proximityDetector)} onChange={(event) =>
          set(event.target.checked
            ? { proximityDetector: expressions[0].id, maximumCharactersBefore: 100, maximumCharactersAfter: 100 }
            : { proximityDetector: undefined, maximumCharactersBefore: 0, maximumCharactersAfter: 0 })} />
        {t("dlp.near")}
      </label>
      {test.proximityDetector && (
        <div className="dlp-counts">
          <label>{t("dlp.nearExpression")}
            <select value={test.proximityDetector} onChange={(event) => set({ proximityDetector: event.target.value })}>
              {expressions.map((each) => <option key={each.id} value={each.id}>{each.displayName}</option>)}
            </select>
          </label>
          {(["maximumCharactersBefore", "maximumCharactersAfter"] as const).map((key) => (
            <label key={key}>{t(key === "maximumCharactersBefore" ? "dlp.nearBefore" : "dlp.nearAfter")}
              <input type="number" min={0} max={1000} value={test[key] ?? 0} onChange={(event) => set({ [key]: within(event.target.value, 0) })} />
            </label>
          ))}
        </div>
      )}
    </div>
  );
  switch (test.function) {
    case "matches_dlp_detector":
      return (
        <>
          <div className="dlp-counts">
            {pick(t("dlp.dataType"), known.types.map((value) => ({ value, name: typeName(value) })).sort((a, b) => a.name.localeCompare(b.name)))}
            <label>{t("dlp.likelihood")}
              <select value={test.likelihood ?? "LIKELY"} onChange={(event) => set({ likelihood: event.target.value })}>
                {Object.entries(likelihoods).map(([value, name]) => <option key={value} value={value}>{t(name)}</option>)}
              </select>
            </label>
            {count(t("dlp.unique"), "minimumUniqueMatchCount")}
            {count(t("dlp.matches"), "minimumMatchCount")}
          </div>
          {near}
        </>
      );
    case "matches_regex_detector":
      return (
        <>
          <div className="dlp-counts">
            {pick(t("dlp.expression"), expressions.map((each) => ({ value: each.id, name: each.displayName })))}
            {count(t("dlp.matches"), "minimumMatchCount")}
          </div>
          {!expressions.length && <p className="ac-choice-body">{t("dlp.noExpressions")}</p>}
          {near}
        </>
      );
    case "matches_word_list": {
      const lists = known.detectors.filter((each) => each.words);
      return (
        <>
          <div className="dlp-counts">
            {pick(t("dlp.wordList"), lists.map((each) => ({ value: each.id, name: each.displayName })))}
            {count(t("dlp.unique"), "minimumUniqueMatchCount")}
            {count(t("dlp.matches"), "minimumMatchCount")}
          </div>
          {!lists.length && <p className="ac-choice-body">{t("dlp.noWordLists")}</p>}
        </>
      );
    }
    case "matches_mime_types": {
      const own = test.values.filter((each) => !(each in fileKinds));
      const kinds = test.values.filter((each) => each in fileKinds);
      return (
        <>
          <div className="dlp-kinds">
            {Object.entries(fileKinds).map(([kind, name]) => (
              <label key={kind} className="ac-choice">
                <input type="checkbox" checked={kinds.includes(kind)} onChange={(event) => set({ values: [...(event.target.checked ? [...kinds, kind] : kinds.filter((each) => each !== kind)), ...own] })} />{t(name)}
              </label>
            ))}
          </div>
          <Listed label={t("dlp.ownKinds")} example="application/x-sqlite3, text/*" values={own} change={(values) => set({ values: [...kinds, ...values] })} />
        </>
      );
    }
    case "is": {
      const [labelId, fieldId, choiceId] = (test.values[0] ?? "").split("/");
      const lists = known.labels.filter((label) => label.id === labelId).flatMap(listsOf);
      return (
        <>
          <div className="dlp-counts">
            <label>{t("dlp.label")}
              <select value={labelId} onChange={(event) => set({ values: [event.target.value] })}>
                <option value="" disabled>{t("dlp.choose")}</option>
                {known.labels.map((label) => <option key={label.id} value={label.id}>{label.properties.title}</option>)}
              </select>
            </label>
            {lists.length > 0 && (
              <label>{t("dlp.labelOption")}
                <select value={fieldId ? `${fieldId}/${choiceId}` : ""} onChange={(event) => set({ values: [event.target.value ? `${labelId}/${event.target.value}` : labelId] })}>
                  <option value="">{t("dlp.labelAny")}</option>
                  {lists.map((field) => (
                    <optgroup key={field.id} label={field.properties.displayName}>
                      {optionsOf(field).map((choice) => <option key={choice.id} value={`${field.id}/${choice.id}`}>{choice.properties.displayName}</option>)}
                    </optgroup>
                  ))}
                </select>
              </label>
            )}
          </div>
          {!known.labels.length && <p className="ac-choice-body">{t("dlp.noLabels")}</p>}
        </>
      );
    }
    case "equals":
      return <Listed label={t("dlp.extensions")} example="xlsx, csv" values={test.values} change={(values) => set({ values })} />;
  }
  return <label>{t("dlp.text")}<input value={test.values[0] ?? ""} maxLength={1000} onChange={(event) => set({ values: [event.target.value] })} /></label>;
}
