// The tabs over the people of a sharing window, which show some of them at a
// time. The keyboard comes to the one shown and the arrows go along them; one
// is shown once it is pressed, by Enter or Space too.
import { aheadKey, backKey } from "@leafen/shared-web/readingSides";

export function PeopleTabs<T extends string>({ label, tabs, shown, onShow }: { label: string; tabs: readonly { tab: T; name: string }[]; shown: T; onShow: (tab: T) => void }) {
  return (
    <div className="share-tabs" role="tablist" aria-label={label} onKeyDown={(event) => {
      const by = event.key === aheadKey() ? 1 : event.key === backKey() ? -1 : 0;
      if (!by) return;
      event.preventDefault();
      const all = [...event.currentTarget.querySelectorAll<HTMLElement>("[role=tab]")];
      all[(all.indexOf(document.activeElement as HTMLElement) + by + all.length) % all.length]?.focus();
    }}>
      {tabs.map(({ tab, name }) => (
        <button key={tab} role="tab" aria-selected={shown === tab} tabIndex={shown === tab ? 0 : -1} onClick={() => onShow(tab)}>
          {name}
        </button>
      ))}
    </div>
  );
}
