import css from "./StartWallpaper.module.css";

/**
 * What the start screen's places stand on: a plain ground, light or dark with
 * the theme, deepening to the far corner, and two of Leafen's leaves there,
 * faint. It stays as the places over it scroll. Along the top it is one
 * colour across, whatever is drawn under it, so the app window's tab goes on
 * into it.
 */
export function StartWallpaper() {
  return (
    <div className={css.ground} aria-hidden="true" data-start-wallpaper="">
      <svg className={css.leaves} viewBox="600 280 400 240" fill="none" strokeLinecap="round">
        <Leaf className={css.large} transform="translate(738 298) rotate(4) scale(2.05)" scale={2.05} />
        <Leaf className={css.small} transform="translate(628 428) rotate(-38) scale(.95)" scale={0.95} />
      </svg>
    </div>
  );
}

/** A leaf: its outline filled a little, its stalk and veins. Its lines are as thin however large it is drawn. */
function Leaf({ className, transform, scale }: { className: string; transform: string; scale: number }) {
  return (
    <g className={className} transform={transform} strokeWidth={1.7 / scale}>
      <path className={css.blade} d="M0 100C-4 44 34 4 104 0C102 66 62 106 0 100Z" />
      <path d="M-20 122C4 94 34 62 76 28M22 78L24 52M22 78L50 80M44 56L48 30M44 56L74 56" />
    </g>
  );
}
