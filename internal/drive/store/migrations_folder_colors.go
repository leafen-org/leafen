package store

// folderColors keeps the color each person gave a folder with what else they
// keep of it (file_user_state): theirs alone, whoever's the folder is. The one
// on the folder itself (files.folder_color_rgb) is what everyone saw before;
// it still shows to whoever gives it none of their own, and is written no more.
const folderColors = `
ALTER TABLE file_user_state ADD COLUMN folder_color_rgb TEXT;
`
