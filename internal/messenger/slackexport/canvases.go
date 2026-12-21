package slackexport

import "encoding/json"

// The canvases an export lists (canvases.json): each as its file, with
// where Slack keeps what it says and where it was shared. A list with
// nothing in it holds one empty string, as Slack writes it.

// Canvas is a canvas an export lists.
type Canvas struct {
	ID       string  `json:"id"`
	Created  int64   `json:"created"`
	Title    string  `json:"title"`
	User     string  `json:"user"`
	Download string  `json:"url_private_download"`
	Shares   []Share `json:"shares"`
}

// Share is a conversation a canvas was shared in.
type Share struct {
	Team    string `json:"team"`
	Channel string `json:"channel"`
}

// Canvases are the canvases an export lists, none for one without the list.
func (export *Export) Canvases() ([]Canvas, error) {
	if export.files["canvases.json"] == nil {
		return nil, nil
	}
	listed, err := readAll[json.RawMessage](export, "canvases.json")
	if err != nil {
		return nil, err
	}
	canvases := []Canvas{}
	for _, one := range listed {
		canvas := Canvas{}
		// What isn't a canvas (the empty string of an empty list) is passed
		// over.
		if json.Unmarshal(one, &canvas) == nil && canvas.ID != "" {
			canvases = append(canvases, canvas)
		}
	}
	return canvases, nil
}
