// The gallery's tab of the organization's own templates, as the original's:
// its people's files by category, each started from by copying it, put in by
// whoever the organization lets, and — where an administrator looks first —
// those that wait, with the administrator's answer.
import { useCallback, useEffect, useState } from "react";
import { FileIcon, MoreVerticalIcon, UploadIcon } from "@leafen/shared-web/icons";
import { t, type MessageKey } from "./i18n";
import { editorAddress, kindInfo, type HomeKind } from "./kinds";
import { openOwnPlace } from "@leafen/shared-web/ownPlaces";
import { Menu, type MenuItem } from "./Menu";
import { PagePicture } from "./PagePicture";
import { SubmitTemplate } from "./SubmitTemplate";
import { organizationTemplates, removeTemplate, updateTemplate, type OrganizationGallery, type OrganizationTemplate, type TemplateCategory } from "./organization";
import { saidOf } from "./refusals";

/** A category as the screens say it: in their language while it has the name it came with. */
export const categoryName = ({ id, name, builtIn }: TemplateCategory) => (builtIn ? t(`templates.category.${id}` as MessageKey) : name);

export function OrganizationTemplates({ kind, language, gallery, disabled, reload, onStart }: {
  kind: HomeKind; language: string; gallery: OrganizationGallery; disabled?: string; reload: () => void; onStart: (template: OrganizationTemplate) => void;
}) {
  const [submitting, setSubmitting] = useState(false);
  const [menu, setMenu] = useState<{ items: MenuItem[]; under: DOMRect } | null>(null);
  const [failed, setFailed] = useState("");
  const run = (change: Promise<unknown>) => void change.then(() => (setFailed(""), reload()), (error: unknown) => setFailed(saidOf(error)));
  const { categories, templates } = gallery;
  const groups = [
    { key: "waiting", label: t("gallery.waiting"), of: templates.filter(({ status }) => status === "PENDING") },
    { key: "declined", label: t("gallery.declined"), of: templates.filter(({ status }) => status === "DECLINED") },
    ...categories.map((category) => ({ key: category.id, label: categoryName(category), of: templates.filter(({ status, categoryId }) => status === "APPROVED" && categoryId === category.id) })),
    { key: "none", label: t("gallery.uncategorized"), of: templates.filter(({ status, categoryId }) => status === "APPROVED" && !categories.some(({ id }) => id === categoryId)) },
  ].filter(({ of }) => of.length);
  const options = (template: OrganizationTemplate): MenuItem[] => [
    { label: t("gallery.openOriginal"), onSelect: () => openOwnPlace(editorAddress(kind, template.fileId)) },
    ...(template.capabilities.canChangeCategory ? [...categories.map((category) => ({
      label: t("gallery.moveTo", { name: categoryName(category) }), checked: category.id === template.categoryId, onSelect: () => run(updateTemplate(template.fileId, { categoryId: category.id })),
    }))] : []),
    ...(template.capabilities.canRemove ? [{ label: t("gallery.remove"), onSelect: () => run(removeTemplate(template.fileId)) }] : []),
  ];
  const submit = gallery.canSubmit && (
    <button className="pill submit-template" onClick={() => setSubmitting(true)}><UploadIcon size={20} />{t("gallery.submit")}</button>
  );
  return (
    <>
      {failed && <p role="alert">{t("home.failed", { message: failed })}</p>}
      {groups.length === 0 ? (
        <div className="empty gallery-empty">
          <span className="gallery-empty-mark" aria-hidden><FileIcon size={72} /></span>
          <p className="empty-title">{t("gallery.none")}</p>
          <p className="muted">{t(gallery.canSubmit ? "gallery.beFirst" : "gallery.noneYet")}</p>
          {submit}
        </div>
      ) : <div className="gallery-submit">{submit}</div>}
      {groups.map(({ key, label, of }) => (
        <section key={key}>
          <h2>{label}</h2>
          <div className="gallery-cards">
            {of.map((template) => (
              <div key={template.fileId} className="own-card">
                <button className="start-card" disabled={Boolean(disabled)} title={disabled ?? template.file.name} onClick={() => onStart(template)}>
                  <span className="start-page marked" style={{ aspectRatio: String(1 / kindInfo[kind].tall) }}>
                    <PagePicture link={template.file.thumbnailLink} kind={kind} />
                  </span>
                  <span className="start-name">{template.file.name.replace(/\.[a-z0-9]+$/iu, "")}</span>
                </button>
                <div className="own-foot">
                  <span className="muted small">{template.submitter.me ? t("home.ownerMe") : template.submitter.displayName || template.submitter.emailAddress}</span>
                  <button className="round small" aria-label={t("home.more")} title={t("home.more")} onClick={(event) => setMenu({ items: options(template), under: event.currentTarget.getBoundingClientRect() })}><MoreVerticalIcon /></button>
                </div>
                {template.status === "PENDING" && gallery.canManage && (
                  <div className="own-answer">
                    <button className="pill primary" onClick={() => run(updateTemplate(template.fileId, { status: "APPROVED" }))}>{t("gallery.approve")}</button>
                    <button className="pill" onClick={() => run(updateTemplate(template.fileId, { status: "DECLINED" }))}>{t("gallery.decline")}</button>
                  </div>
                )}
              </div>
            ))}
          </div>
        </section>
      ))}
      {submitting && <SubmitTemplate kind={kind} language={language} gallery={gallery} onClose={() => setSubmitting(false)} onDone={() => (setSubmitting(false), reload())} />}
      {menu && <Menu items={menu.items} under={menu.under} onClose={() => setMenu(null)} />}
    </>
  );
}

/** The organization's gallery for a kind, read again when asked; null before it is read, or where it can't be. */
export function useOrganizationGallery(kind: HomeKind): [OrganizationGallery | null, () => void] {
  const [gallery, setGallery] = useState<OrganizationGallery | null>(null);
  const load = useCallback(() => {
    void organizationTemplates(kindInfo[kind].mimeTypes).then(setGallery, () => undefined);
  }, [kind]);
  useEffect(load, [load]);
  return [gallery, load];
}
