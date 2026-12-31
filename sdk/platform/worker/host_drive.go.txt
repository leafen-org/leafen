//go:build wasip1

package main

import (
	"encoding/json"
	"strconv"
	"strings"
)

// The app's own files in the drive, and running code others wrote, as host.go
// has the rest of the SDK.

//go:wasmimport extism:host/user leafen_run
func leafenRun(offset uint64) uint64

// codeRun runs a WebAssembly module others wrote, shut in with nothing but its
// input (the manifest's plugins): one of the package's by its path under
// run/, or one of the app's files by its ID. ms and memoryMB are 0 for 200
// milliseconds and 64 MB.
func codeRun(packaged, file, input string, ms, memoryMB int) (string, error) {
	module := map[string]string{"package": packaged}
	if file != "" {
		module = map[string]string{"file": file}
	}
	answer := struct {
		Output string `json:"output"`
	}{}
	err := ask(leafenRun, map[string]any{"module": module, "input": input, "ms": ms, "memoryMb": memoryMB}, &answer)
	return answer.Output, err
}

// driveReply is what the drive answered the app: JSON in Body, a file's bytes
// in Blob.
type driveReply struct {
	Status int               `json:"status"`
	Header map[string]string `json:"header"`
	Body   json.RawMessage   `json:"body"`
	Blob   []byte            `json:"blob"`
}

// callDrive asks the drive for the app itself; the drive's no is a
// *hostRefusal too, its Reason the drive's own ("notFound" …).
func callDrive(request map[string]any) (driveReply, error) {
	request["as"] = "app"
	answer := driveReply{}
	if err := ask(leafenCall, request, &answer); err != nil {
		return answer, err
	}
	if answer.Status >= 400 {
		refused := struct {
			Error struct {
				Message string `json:"message"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}{}
		_ = json.Unmarshal(answer.Body, &refused)
		no := &hostRefusal{Message: refused.Error.Message, Statement: -1}
		if len(refused.Error.Errors) > 0 {
			no.Reason = refused.Error.Errors[0].Reason
		}
		if no.Message == "" {
			no.Message = "the drive answered " + strconv.Itoa(answer.Status)
		}
		return answer, no
	}
	return answer, nil
}

// driveFile is one of the app's files or folders.
type driveFile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"mimeType"`
	Size string `json:"size"`
}

const (
	driveFiles  = "/drive/v3/files"
	driveFolder = "application/vnd.google-apps.folder"
	// filePart is how much of a file goes in one call, which takes 1 MB at most.
	filePart = 768 << 10
)

// filePlace is the ID of a folder of the app's by its name, in the folder in
// ("" for the place's top), made the first time it is asked for.
func filePlace(name, in string) (string, error) {
	if in == "" {
		in = "root"
	}
	quoted := make([]byte, 0, len(name))
	for index := 0; index < len(name); index++ {
		if name[index] == '\\' || name[index] == '\'' {
			quoted = append(quoted, '\\')
		}
		quoted = append(quoted, name[index])
	}
	found := struct {
		Files []driveFile `json:"files"`
	}{}
	answer, err := callDrive(map[string]any{"path": driveFiles + "?fields=files(id)&q=" + driveEscaped("'"+in+"' in parents and trashed = false and mimeType = '"+driveFolder+"' and name = '"+string(quoted)+"'")})
	if err == nil {
		err = json.Unmarshal(answer.Body, &found)
	}
	if err != nil || len(found.Files) > 0 {
		if err != nil {
			return "", err
		}
		return found.Files[0].ID, nil
	}
	made := driveFile{}
	answer, err = callDrive(map[string]any{"method": "POST", "path": driveFiles + "?fields=id",
		"body": map[string]any{"name": name, "mimeType": driveFolder, "parents": []string{in}}})
	if err == nil {
		err = json.Unmarshal(answer.Body, &made)
	}
	return made.ID, err
}

// filePut keeps a file in a folder of the app's ("" for the place's top), and
// gives its ID. mimeType "" goes by the name.
func filePut(name, mimeType, in string, content []byte) (string, error) {
	about := map[string]any{"name": name}
	if in != "" {
		about["parents"] = []string{in}
	}
	if mimeType != "" {
		about["mimeType"] = mimeType
	}
	header := map[string]string{"X-Upload-Content-Length": strconv.Itoa(len(content))}
	answer, err := callDrive(map[string]any{"method": "POST", "path": "/upload" + driveFiles + "?uploadType=resumable&fields=id", "body": about, "header": header})
	if err != nil {
		return "", err
	}
	session := answer.Header["location"]
	for from := 0; from == 0 || from < len(content); from += filePart {
		part := content[from:min(from+filePart, len(content))]
		sent := map[string]any{"method": "PUT", "path": session, "blob": part}
		if len(content) > 0 {
			sent["header"] = map[string]string{"Content-Range": "bytes " + strconv.Itoa(from) + "-" + strconv.Itoa(from+len(part)-1) + "/" + strconv.Itoa(len(content))}
		}
		if answer, err = callDrive(sent); err != nil {
			return "", err
		}
	}
	made := driveFile{}
	err = json.Unmarshal(answer.Body, &made)
	return made.ID, err
}

// fileKeep puts a file a person sent (upload in the screen module, or an agent's
// "leafen-file") in a folder of the app's ("" for the place's top), under a new
// name where one is given. Until an action of the same person's does it, the
// file waits, there for no one else, and a day later it is gone.
func fileKeep(id, name, in string) error {
	if in == "" {
		in = "root"
	}
	about := map[string]any{}
	if name != "" {
		about["name"] = name
	}
	_, err := callDrive(map[string]any{"method": "PATCH", "path": driveFiles + "/" + id + "?fields=id&addParents=" + in, "body": about})
	return err
}

// fileRead is a file's content.
func fileRead(id string) ([]byte, error) {
	content := []byte{}
	for {
		answer, err := callDrive(map[string]any{"path": driveFiles + "/" + id + "?alt=media",
			"header": map[string]string{"Range": "bytes=" + strconv.Itoa(len(content)) + "-" + strconv.Itoa(len(content)+filePart-1)}})
		if answer.Status == 416 {
			// An empty file has no part to give.
			return content, nil
		}
		if err != nil {
			return nil, err
		}
		content = append(content, answer.Blob...)
		if answer.Status != 206 || len(answer.Blob) < filePart {
			return content, nil
		}
	}
}

// fileViewers says whom a file, or a folder and what is in it, is given to:
// these people, by their IDs, everyone who uses the app, or with neither no
// one. Those a folder above it is given to see it all the same, as do the app
// and who manages it. With someone among them who may not use the app it is
// refused, and whom it is given to stays as it was.
func fileViewers(id string, everyone bool, people ...string) error {
	path := driveFiles + "/" + id + "/permissions"
	given := struct {
		Permissions []struct {
			ID      string `json:"id"`
			Details []struct {
				Inherited bool `json:"inherited"`
			} `json:"permissionDetails"`
		} `json:"permissions"`
	}{}
	answer, err := callDrive(map[string]any{"path": path + "?fields=permissions(id,permissionDetails)"})
	if err == nil {
		err = json.Unmarshal(answer.Body, &given)
	}
	if err != nil {
		return err
	}
	wanted := map[string]map[string]any{}
	for _, person := range people {
		wanted[person] = map[string]any{"type": "user", "role": "reader", "emailAddress": person}
	}
	if everyone {
		wanted["everyone"] = map[string]any{"type": "domain", "role": "reader"}
	}
	ended := []string{}
	for _, one := range given.Permissions {
		if len(one.Details) > 0 && one.Details[0].Inherited {
			continue
		}
		if _, stays := wanted[one.ID]; stays {
			delete(wanted, one.ID)
		} else {
			ended = append(ended, one.ID)
		}
	}
	// Given before any is taken back, so that one refused changes nothing.
	added := []string{}
	for id, permission := range wanted {
		if _, err := callDrive(map[string]any{"method": "POST", "path": path, "body": permission}); err != nil {
			for _, id := range added {
				_, _ = callDrive(map[string]any{"method": "DELETE", "path": path + "/" + id})
			}
			return err
		}
		added = append(added, id)
	}
	for _, id := range ended {
		if _, err := callDrive(map[string]any{"method": "DELETE", "path": path + "/" + id}); err != nil {
			return err
		}
	}
	return nil
}

// fileTrash puts a file, or a folder and what is in it, in the app's trash,
// where it stays 30 days: only the app and who manages it have it there.
func fileTrash(id string) error {
	_, err := callDrive(map[string]any{"method": "PATCH", "path": driveFiles + "/" + id, "body": map[string]bool{"trashed": true}})
	return err
}

// driveEscaped is text as an address's query takes it.
func driveEscaped(text string) string {
	const hex = "0123456789ABCDEF"
	escaped := make([]byte, 0, 3*len(text))
	for index := 0; index < len(text); index++ {
		letter := text[index]
		if letter >= 'a' && letter <= 'z' || letter >= 'A' && letter <= 'Z' || letter >= '0' && letter <= '9' {
			escaped = append(escaped, letter)
			continue
		}
		escaped = append(escaped, '%', hex[letter>>4], hex[letter&15])
	}
	return string(escaped)
}

// shareAsked is the input of an action that gives out what someone shares by a
// link (the manifest's share.setups[].out): what is shared (its key), which one
// — the ID the screen gave share() —, and whether its content is left out.
type shareAsked struct {
	Key       string `json:"key"`
	ID        string `json:"id"`
	ShapeOnly bool   `json:"shapeOnly"`
}

// shareGiven is what it answers, up to 1 MB. Files are IDs of the app's files
// that go along; name them in Data by the same IDs.
type shareGiven struct {
	Title string   `json:"title"`
	Data  any      `json:"data"`
	Files []string `json:"files,omitempty"`
}

// shareCame is the input of the action that takes it in (in): what the other
// app gave (Data) in the shape of its version, each file's ID there with its new
// one here, and who here has each of its roles, "" for none. With Undo set it is
// asked to take away what it answered that Ref for, once or again.
type shareCame struct {
	Key     string            `json:"key"`
	Version int               `json:"version"`
	Data    json.RawMessage   `json:"data"`
	Files   map[string]string `json:"files"`
	People  map[string]string `json:"people"`
	Undo    string            `json:"undo"`
}

// shareTaken is what that answers: where in the app it opens, as go(open) takes
// it, and what the app finds it by again.
type shareTaken struct {
	Opens string `json:"opens"`
	Ref   string `json:"ref"`
}

// shareRead reads what came into value, with the new ID of each file and the
// account of each person in the place of what stood for them there.
func shareRead(came shareCame, value any) error {
	pairs := []string{}
	for was, is := range came.Files {
		pairs = append(pairs, strconv.Quote(was), strconv.Quote(is))
	}
	for role, account := range came.People {
		pairs = append(pairs, strconv.Quote("role:"+role), strconv.Quote(account))
	}
	return json.Unmarshal([]byte(strings.NewReplacer(pairs...).Replace(string(came.Data))), value)
}
