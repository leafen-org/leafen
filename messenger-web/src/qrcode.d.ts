// What the messenger uses of the qrcode package: a text's code as a picture.
declare module "qrcode" {
  export function toDataURL(text: string, options?: { margin?: number; width?: number }): Promise<string>;
}
