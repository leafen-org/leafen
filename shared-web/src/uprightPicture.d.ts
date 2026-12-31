export {};

declare global {
  /** Photos the right way up by their pixels (uprightPicture.js): there once that is imported. */
  var leafenUpright: {
    picture<Picture extends Blob>(file: Picture): Promise<Picture>;
    chosen(event: Event): void;
  };
}
