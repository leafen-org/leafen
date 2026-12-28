/**
 * A map's pin: a drop 20.3 by 25.5 with its 1.5px edge, its point at the
 * middle of the foot of its 22 by 26 box, a hole in its round. Its colors are
 * its button's (DatabaseMapView.module.css).
 */
export function MapPinMark() {
  return (
    <svg width="22" height="26" viewBox="0 0 22 26" overflow="visible" aria-hidden="true">
      <path d="M11 25.25 3.81 16.7a9.4 9.4 0 1 1 14.38 0Z" data-pin-drop />
      <circle cx="11" cy="10.65" r="3" data-pin-hole />
    </svg>
  );
}
