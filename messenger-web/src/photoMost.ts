// The most a picture put up here may weigh — a person's photo, the
// workspace's logo, a workflow's picture —, as the server keeps it and as
// Slack's are: 10 MB.
export const PHOTO_MOST_MB = 10;

/** Whether a picture weighs more than the server takes. */
export const tooHeavy = (file: File) => file.size > PHOTO_MOST_MB << 20;
