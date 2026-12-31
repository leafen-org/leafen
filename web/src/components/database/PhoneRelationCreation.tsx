import { useLayoutEffect, useRef, type KeyboardEvent } from "react";
import { useTranslation } from "react-i18next";
import { ArrowUpRightIcon, DotsHorizontal, LinkedViewIcon } from "@/icons/leafen";
import { SheetGuideGroup } from "@/components/GuideHelp";
import { SearchClearButton } from "@/components/PageActionSearch";
import { fieldEnter } from "@/lib/fieldKeyBoundary";
import { ArrowsExpandHorizontal, NumbersIcon } from "../icons";
import { PlaceLine } from "../PlaceLine";
import { PhoneSheetGroup, PhoneSheetRow, PhoneSheetSwitch, phoneSheetStyles, usePhoneSheetHead } from "../shell/PhoneSheet";
import { DataSourceMark } from "./DataSourceMark";
import { PhoneSettingChoice, PhoneSettingRow } from "./PhonePropertySettings";
import { useRelationCreation, type RelationCreationAsk } from "./useRelationCreation";
import builderStyles from "./PhonePageLayoutBuilder.module.css";
import linkStyles from "./DatabaseLinkPhoneSheets.module.css";
import styles from "./PhoneRelationCreation.module.css";

/**
 * A relation's database, then the relation, as screens of the sheet its type
 * was chosen in ("새 속성", PhoneNewPropertySheet), not a window over it:
 * "‹ 연결 대상", a search over "기존 데이터 소스", each with where it sits under
 * its name, five before "⋯ N개 더 보기"; one chosen, "‹ 새 관계형", its name, its
 * database, its limit and its related property in the sheet's rows, and the
 * blue button that makes it. "‹" goes back a screen, to the types from the
 * databases, what was typed there kept. No field takes the focus as its
 * screen comes, no keyboard raised over it.
 */
export function PhoneRelationCreation({ onBack, ...ask }: RelationCreationAsk & {
  /** "‹" from the databases: the types it was chosen among. */
  onBack(): void;
}) {
  const { t } = useTranslation(["propertyTypeConfig", "databaseView"]);
  const relation = useRelationCreation(ask);
  const { targetDatabase, self, returnTarget, busy, twoWay } = relation;
  const screenRef = useRef<HTMLDivElement>(null), searchRef = useRef<HTMLInputElement>(null);
  usePhoneSheetHead({
    title: t(targetDatabase ? "newRelation" : "relationTarget"),
    onBack: () => {
      if (busy) return;
      if (targetDatabase) relation.returnToTargets(false);
      else if (returnTarget) relation.chooseTarget(returnTarget, true);
      else onBack();
    },
  });
  // Each screen from its top, however far down the one before it was scrolled.
  const screen = targetDatabase ? "relation" : "targets";
  useLayoutEffect(() => { if (screenRef.current?.parentElement) screenRef.current.parentElement.scrollTop = 0; }, [screen]);
  const enterCreates = (event: KeyboardEvent<HTMLInputElement>) => {
    if (!fieldEnter(event)) return;
    event.preventDefault();
    void relation.create();
  };
  if (!targetDatabase) return (
    <div ref={screenRef} className={phoneSheetStyles.stack} data-phone-relation-creation="targets">
      <label className={linkStyles.search}>
        <input ref={searchRef} value={relation.search} placeholder={t("connectDataSource")} aria-label={t("connectDataSource")}
          maxLength={ask.context.bounds.maxSearchCharacters} onChange={(event) => relation.setSearch(event.target.value)}
          onKeyDown={(event) => {
            // No row is lit here to say which it would take: it only puts the keyboard away over them.
            if (!fieldEnter(event)) return;
            event.preventDefault();
            event.currentTarget.blur();
          }} />
        <SearchClearButton value={relation.search} inputRef={searchRef} onClear={() => relation.setSearch("")} />
      </label>
      <PhoneSheetGroup label={t("existingDataSources")} className={relation.none ? linkStyles.bare : undefined}>
        {relation.shownDatabases.map((database) => (
          <PhoneSheetRow key={database.id} icon={<span className={linkStyles.mark}><DataSourceMark source={database.mark ?? {}} /></span>} more={false}
            label={relation.nameOf(database)} description={database.place?.length ? <PlaceLine place={database.place} /> : undefined}
            // The database it is made in says so, as its window's ⓘ does.
            value={database.id === ask.databaseId ? t("thisDatabaseSuffix") : undefined}
            onPress={() => relation.chooseTarget(database.id)} data={{ "data-relation-target": database.id }} />
        ))}
        {relation.more > 0 ? <PhoneSheetRow icon={<DotsHorizontal size="regular" />} more={false} muted
          label={t("databaseView:showMoreDataSources", { count: relation.more })} onPress={relation.showMore} data={{ "data-relation-targets-more": "" }} /> : null}
        {relation.none ? <p className={linkStyles.empty}>{t("noDatabasesFound")}</p> : null}
      </PhoneSheetGroup>
    </div>
  );
  return (
    <div ref={screenRef} className={phoneSheetStyles.stack} data-phone-relation-creation="relation">
      <PhoneSheetGroup label={t("propertyName")}>
        <input className={builderStyles.search} value={relation.propertyName} aria-label={t("propertyName")} disabled={busy}
          maxLength={ask.context.bounds.maxNameCharacters} onChange={(event) => relation.setPropertyName(event.target.value)} onKeyDown={enterCreates}
          data-relation-name />
      </PhoneSheetGroup>
      {/* The rows as the relation's own settings have them (PropertyRelationConfig). */}
      <PhoneSheetGroup>
        <PhoneSettingRow label={t("relationTarget")} icon={<LinkedViewIcon size="small" />} value={relation.targetName}
          valueIcon={self ? undefined : <DataSourceMark source={targetDatabase.mark ?? {}} />} disabled={busy} onClick={() => relation.returnToTargets()}
          data-relation-target-row="" />
        <PhoneSettingChoice label={t("relationLimit")} icon={<NumbersIcon size="regular" />} value={relation.limitOne ? "one" : "none"}
          shown={t(relation.limitOne ? "relationLimitOne" : "relationLimitNone")} disabled={busy}
          options={[{ value: "one", label: t("relationLimitOne") }, { value: "none", label: t("relationLimitNone") }]}
          onChange={(value) => relation.setLimitOne(value === "one")} />
        <PhoneSheetRow label={t(self ? "twoWayRelation" : "twoWayRelationSetting")} more={false} disabled={busy}
          icon={self ? <ArrowUpRightIcon size="small" /> : <ArrowsExpandHorizontal size="small" />} value={<PhoneSheetSwitch on={twoWay} />}
          onPress={() => relation.setTwoWay((on) => !on)} data={{ "data-relation-two-way": String(twoWay) }} />
      </PhoneSheetGroup>
      {twoWay ? (
        <PhoneSheetGroup label={t("relatedPropertyName")}>
          <input className={builderStyles.search} value={relation.reciprocalName} placeholder={relation.reciprocalDefault} aria-label={t("relatedPropertyName")}
            disabled={busy} maxLength={ask.context.bounds.maxNameCharacters} onChange={(event) => relation.setReciprocalName(event.target.value)}
            onKeyDown={enterCreates} />
        </PhoneSheetGroup>
      ) : null}
      <button type="button" className={styles.add} disabled={busy || !relation.propertyName.trim()} onClick={() => void relation.create()} data-relation-add>
        {t("addRelation")}
      </button>
      <SheetGuideGroup place="relations" />
    </div>
  );
}
