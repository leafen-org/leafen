package v3

import (
	"io"
	"net/http"
	"strings"
)

// The guide an agent follows to move a person's files in from another drive
// (drive-import-guide): how the source gives them out with no app of the
// person's to register and no key of theirs handed to anyone, how their
// computer sends them to the import's address, and what to tell and ask the
// person when.

// importGuide answers the guide for a source.
func (api *API) importGuide(response http.ResponseWriter, request *http.Request, _ member) {
	way, known := importWays[request.URL.Query().Get("source")]
	if !known {
		writeInvalid(response, "source is one of googleDrive, dropbox, oneDrive and sharePoint.")
		return
	}
	response.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	_, _ = io.WriteString(response, strings.TrimSpace(guideStart)+"\n\n"+strings.TrimSpace(way)+"\n\n"+strings.TrimSpace(guideEnd)+"\n")
}

const guideStart = `
# Moving files into Leafen Drive

The files go from the person's computer straight to the import's own address (door) by a command you run there. Never read
them into the conversation, and never ask for a password, key or token. Do every step yourself; leave the person only a
login or a permission press that is theirs, and say which.

What comes as it was: folders, names, each file's bytes, when it was made and last changed, its ID, owner and path at the
source. Google's own documents come as Word, Excel and PowerPoint files. What was shared is listed and shared again only
when the person says with whom. Nothing at the source changes.

drive-import-start answers door, an address for this move alone, and doorLogin, the line that logs in to it. Write that line
as it is into a file named door.login that this account alone reads (chmod 600), with your own file tool, in the folder you
run the commands below in. They read it there: never put it in a command. DOOR below is the door.
`

const guideTakeout = `
## From Google Drive: its own export

1. In the person's browser open https://takeout.google.com/settings/takeout/custom/drive, which has Drive alone selected, and
   make sure it shows the account to move (the picture at the top right). In Drive's "Advanced settings" turn on "Include additional information about files and folders": it carries each item's
   ID, owner, times, star and sharing. Leave its formats as they are (DOCX, XLSX, PPTX).
2. Next step: send a download link, export once, .zip, 50 GB. Create the export. Google prepares it on its own — minutes,
   or days for a large drive — and mails when it is ready. Say so, and go on then.
3. Download every part to the person's computer. Google may ask them to log in again: that is theirs to do.
4. Show the person the plan — how many ZIPs, how large, into which folder — and wait for their yes. Then call
   drive-import-start with source googleDrive and archives, each ZIP's file name and size in bytes.
5. Send each ZIP, n counting from 0 in the order you gave them (macOS, Linux; on Windows do the same with curl.exe). It
   goes on from where it was if it is cut off:

       U='DOOR/archives/0'; F='/path/takeout-….zip'; send() { curl -fsS --netrc-file door.login "$@"; }
       until [ "$(send "$U")" = done ]; do send -C "$(send "$U")" -T "$F" "$U" >/dev/null || sleep 5; done

   The drive unpacks each as it comes. Follow with drive-import-status until its state is done.

Takeout holds only what the person owns in My Drive. For "Shared with me" or a shared drive they want too, open the folder
in Google Drive, choose Download, and bring that ZIP by another import of the same source: it has no owners or sharing.

If the person has rclone set up for their Google Drive with a client ID of their own, the list way brings shared drives and
more: follow drive-import-guide for dropbox, with that remote and "rclone lsjson -R --hash --metadata
--drive-metadata-permissions read" for the list.
`

const guideList = `
## From {name}: copied by rclone

rclone (https://rclone.org) copies from {name} with its own registration there, so the person only logs in and allows it in
their browser. If it isn't on their computer, ask before you install it.

1. Connect it once: {config}. A browser opens; the person logs in and allows it.
2. Call drive-import-start with source {source} and list true, and write door.login.
3. Send the list of what there is; the answer is the import with its plan:

       rclone lsjson -R --hash {metadata}src: > list.json && curl -fsS --netrc-file door.login -T list.json 'DOOR/list'

   Show the person the plan — how many files and folders, how large, what is here already — and wait for their yes.
4. Copy what it needs:

       curl -fsS --netrc-file door.login 'DOOR/needed' > needed.txt
       export RCLONE_WEBDAV_USER="$(awk '{print $3}' door.login)" RCLONE_WEBDAV_PASS="$(awk '{print $5}' door.login | rclone obscure -)"
       rclone copy src: :webdav: --webdav-url 'DOOR/dav' --webdav-vendor owncloud --files-from-raw needed.txt \
         --no-check-dest --inplace --transfers 8 --retries 3

   Cut off, or some failed? Run this step again: only what is still missing is needed. Follow with drive-import-status.
5. When needed is empty, or what is left can't come, call drive-import-finish and wait until its state is done.

A file in two versions or that rclone can't copy can be sent by itself:
curl -fsS --netrc-file door.login -T FILE 'DOOR/content?path=PATH'. With "versions" in the list (id and modifiedTime), an
earlier version goes to 'DOOR/content?id=ID&version=VERSION' once the file is here.
`

const guideEnd = `
## Then

- Delete door.login; its door is closed once the import is done.
- Read drive-import-list-left: everything that didn't come, with why, is part of your report, never left unsaid.
  drive-import-check compares what came with what was listed.
- Call drive-import-list-shares. If items were shared, show the person with whom, and who of them is here (match); share
  with those they say by drive-import-share. Nobody is told.
- To bring what changed since, do the same again: the drive finds each item it has, wherever it was moved here, brings
  only what changed at the source, and leaves what was changed or deleted here as it is. It never deletes anything.
- If it stops (state stopped), its reason says what to do; drive-import-resume goes on.

## For a whole organization

An administrator moves everyone's files, or team folders, as one data migration: drive-save-data-migration with a line for
each person or folder — whose files there go to whom, or to which shared drive, here. Ask the administrator for that list,
and show it back before anything moves. Then bring each line as above, with drive-start-data-migration-line in place of
drive-import-start: each person's export is theirs to make, or the source's administrator's. Follow all of it with
drive-get-data-migration, and share again at the end with drive-share-data-migration, once the people there are named here.
`

// importWays are the guides' middles, by source.
var importWays = func() map[string]string {
	ways := map[string]string{"googleDrive": guideTakeout}
	for source, words := range map[string][]string{
		"dropbox":    {"Dropbox", "`rclone config create src dropbox`", ""},
		"oneDrive":   {"OneDrive", "`rclone config create src onedrive` (for a work or school account, add drive_type business)", "--metadata --onedrive-metadata-permissions read "},
		"sharePoint": {"SharePoint", "`rclone config`, storage onedrive, and choose the SharePoint site and its document library when it asks; name it src", "--metadata --onedrive-metadata-permissions read "},
	} {
		ways[source] = strings.NewReplacer("{name}", words[0], "{config}", words[1], "{metadata}", words[2], "{source}", source).Replace(guideList)
	}
	return ways
}()
