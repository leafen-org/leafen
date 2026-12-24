package messenger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"

	"leafen.org/leafen/internal/messenger/canvasdoc"
	"leafen.org/leafen/internal/messenger/slackapi"
)

// The MCP server's tools of canvases and files: a canvas read as Markdown
// with its sections by their IDs, made and changed by them, and a file read
// and uploaded.

// mcpSections are a canvas's sections by their IDs, in its order, each as
// Markdown.
type mcpSections [][2]string

func (sections mcpSections) MarshalJSON() ([]byte, error) {
	said := strings.Builder{}
	said.WriteString("{")
	for at, one := range sections {
		if at > 0 {
			said.WriteString(",")
		}
		said.WriteString(mcpSaid(one[0]) + ":" + mcpSaid(one[1]))
	}
	return []byte(said.String() + "}"), nil
}

// canvas is a canvas the person may read, as Markdown under its title, and
// its sections.
func (c *mcpCaller) canvas(ctx context.Context, id string) (string, mcpSections, error) {
	answer, err := c.call(ctx, "canvases.getContent", map[string]any{"canvas_id": id})
	if err != nil {
		return "", nil, err
	}
	content, _ := answer["document_content"].(map[string]any)
	sections := mcpSections{}
	file, err := c.as.data.FileByID(ctx, id)
	if err != nil {
		return "", nil, err
	}
	state, err := c.web.canvasState(ctx, c.as, file)
	if err != nil {
		return "", nil, err
	}
	canvas, err := canvasdoc.Read(state)
	if err != nil {
		return "", nil, err
	}
	for _, block := range canvas.Blocks {
		if words := strings.TrimSpace(canvasdoc.Markdown([]canvasdoc.Node{block})); words != "" && block.Attr("id") != "" {
			sections = append(sections, [2]string{block.Attr("id"), words})
		}
	}
	return "# " + mcpArg(answer, "title") + "\n\n" + strings.TrimSpace(mcpArg(content, "markdown")), sections, nil
}

func mcpReadCanvas(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	id := mcpArg(args, "canvas_id")
	markdown, sections, err := c.canvas(ctx, id)
	if err != nil {
		return "", err
	}
	return mcpSaid(map[string]any{"canvas_id": id, "markdown_content": markdown, "section_id_mapping": sections}), nil
}

// linkOf is a file's address, "" where it can't be read.
func (c *mcpCaller) linkOf(ctx context.Context, id string) string {
	info, _ := c.call(ctx, "files.info", map[string]any{"file": id})
	file, _ := info["file"].(map[string]any)
	return mcpArg(file, "permalink")
}

func mcpCreateCanvas(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	made, err := c.call(ctx, "canvases.create", map[string]any{"title": mcpArg(args, "title"),
		"document_content": map[string]any{"type": "markdown", "markdown": mcpArg(args, "content")}})
	if err != nil {
		return "", err
	}
	id := mcpArg(made, "canvas_id")
	return mcpSaid(map[string]any{"canvas_id": id, "canvas_url": c.linkOf(ctx, id)}), nil
}

// canvasChange is one change a call asks of a canvas: beside a section, in
// its place, or of the whole canvas where none is named.
func canvasChange(kind, section, content string) (map[string]any, error) {
	operation, known := map[string][2]string{"append": {"insert_at_end", "insert_after"}, "prepend": {"insert_at_start", "insert_before"}, "replace": {"replace", "replace"}, "delete": {"", "delete"}}[kind]
	if !known {
		return nil, &mcpRefusal{"execution_failed: invalid_arguments: " + kind + ", append, prepend, replace, delete"}
	}
	change := map[string]any{"operation": operation[0]}
	if section != "" {
		change["operation"], change["section_id"] = operation[1], section
	}
	if change["operation"] == "" {
		return nil, &mcpRefusal{"missing_required_field: section_id: a section is deleted by its ID, as slack_read_canvas gives it"}
	}
	if kind != "delete" {
		change["document_content"] = map[string]any{"type": "markdown", "markdown": content}
	}
	return change, nil
}

// mcpUpdateCanvas changes a canvas: every change of sections at once, or
// none of them.
func mcpUpdateCanvas(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	changes, id := []any{}, mcpArg(args, "canvas_id")
	given, _ := args["sections"].([]any)
	for _, one := range given {
		asked, _ := one.(map[string]any)
		change, err := canvasChange(mcpArg(asked, "edit_type"), mcpArg(asked, "section_id"), mcpArg(asked, "content"))
		if err != nil {
			return "", err
		}
		changes = append(changes, change)
	}
	if content := mcpArg(args, "content"); len(changes) == 0 && content != "" {
		change, err := canvasChange(cmpOr(mcpArg(args, "action"), "append"), mcpArg(args, "section_id"), content)
		if err != nil {
			return "", err
		}
		changes = append(changes, change)
	}
	if len(changes) == 0 {
		return "", &mcpRefusal{"missing_required_field: give the changes in sections, or one change's content"}
	}
	if _, err := c.call(ctx, "canvases.edit", map[string]any{"canvas_id": id, "changes": changes}); err != nil {
		if strings.HasPrefix(c.detail, "section_id not found") {
			return "", &slackapi.Error{Code: "target_section_not_found"}
		}
		return "", err
	}
	_, sections, err := c.canvas(ctx, id)
	if err != nil {
		return "", err
	}
	return mcpSaid(map[string]any{"canvas_id": id, "section_id_mapping": sections, "canvas_url": c.linkOf(ctx, id)}), nil
}

// mcpReadFile reads a file: what it is, and its words where it is words, set
// apart by a mark nobody who wrote them could have written.
func mcpReadFile(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	id := mcpArg(args, "file_id")
	answer, err := c.call(ctx, "files.info", map[string]any{"file": id, "content": true, "content_from": mcpArg(args, "cursor")})
	if err != nil {
		return "", err
	}
	file, _ := answer["file"].(map[string]any)
	kind, next := mcpArg(file, "mimetype"), mcpArg(file, "content_next")
	text, worded := file["content"].(string)
	if mcpArg(file, "mode") == "quip" && c.scopes["canvases:read"] {
		if text, _, err = c.canvas(ctx, id); err != nil {
			return "", err
		}
		kind, next, worded = "text/markdown", "", true
	}
	said := "File ID: " + mcpArg(file, "id") + "\nTitle: " + cmpOr(mcpArg(file, "title"), mcpArg(file, "name")) + "\nMIME Type: " + kind + "\nSize: " + mcpArg(file, "size") + " Bytes\nCreated: " +
		c.when(ctx, mcpArg(file, "created")) + "\n\n"
	switch {
	case mcpArg(file, "mode") == "quip" && !worded:
		return said + "This is a canvas: read it with slack_read_canvas.", nil
	case mcpArg(file, "mode") == "list":
		return said + "This is a list: read it with slack_read_list.", nil
	case !worded:
		return said + "Its content isn't plain text, so it can't be read here. It is at " + mcpArg(file, "permalink"), nil
	}
	mark := make([]byte, 16)
	_, _ = rand.Read(mark)
	tag := "file_content_" + hex.EncodeToString(mark)
	said += "<" + tag + ">\n" + text + "\n</" + tag + ">"
	if next != "" {
		said += "\n\nThis is a part of it. " + mcpMore(next)
	}
	return said, nil
}

func mcpUploadURL(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	length := cmpOr(mcpArg(args, "content_length"), mcpArg(args, "length"))
	answer, err := c.call(ctx, "files.getUploadURLExternal", map[string]any{"filename": mcpArg(args, "filename"), "length": length, "alt_txt": mcpArg(args, "alt_txt")})
	if err != nil {
		return "", err
	}
	return mcpResult("Upload URL generated successfully!\n\nFile ID: " + mcpArg(answer, "file_id") + "\nUpload URL: " + mcpArg(answer, "upload_url") +
		"\n\nWhat to do with it:\n1. POST the file's bytes to the upload URL, all " + length + " of them, with the file's own Content-Type\n2. Then finish it by its File ID with slack_complete_file_upload"), nil
}

func mcpCompleteUpload(ctx context.Context, c *mcpCaller, args map[string]any) (string, error) {
	id := mcpArg(args, "file_id")
	files, _ := json.Marshal([]map[string]any{{"id": id, "title": mcpArg(args, "title")}})
	complete := map[string]any{"files": string(files)}
	if channel := mcpArg(args, "channel_id"); channel != "" {
		place, err := c.conversation(ctx, channel)
		if err != nil {
			return "", err
		}
		words := cmpOr(mcpArg(args, "initial_comment"), mcpArg(args, "message"))
		complete["channel_id"], complete["initial_comment"], complete["thread_ts"] = place, mrkdwn(words), mcpArg(args, "thread_ts")
	}
	answer, err := c.call(ctx, "files.completeUploadExternal", complete)
	if err != nil {
		return "", err
	}
	done, _ := answer["files"].([]any)
	file := map[string]any{}
	if len(done) > 0 {
		file, _ = done[0].(map[string]any)
	}
	return mcpResult("File upload completed successfully!\n\nFile ID: " + id + "\nTitle: " + cmpOr(mcpArg(file, "title"), mcpArg(file, "name")) + "\nLink: " + cmpOr(mcpArg(file, "permalink"), c.linkOf(ctx, id)) + "\n"), nil
}
