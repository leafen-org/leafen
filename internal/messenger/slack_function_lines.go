package messenger

import "leafen.org/leafen/internal/messenger/workflowdoc"

// What an app's activity says of a step that is one of the manifest's built-in
// functions, as the Web API's apps.activities.list: the function by the ID and
// the title that API gives it, begun and ended as a function of its own (its
// function_type) within the step's lines, and, of a few that write a message,
// where it was written — the conversation and the person it was told, and the
// message it made. Nothing else a step is told or gives is said: not the words
// of a message, not a form's answers.

// slackFunctionLine is how the activity names one of the built-in functions,
// and what it says of the step: the inputs and outputs it names.
type slackFunctionLine struct {
	id, title     string
	inputs, gives []string
}

// slackFunctionLines are the built-in functions as its activity names them.
var slackFunctionLines = map[string]slackFunctionLine{
	"add_bookmark":               {id: "Fn010W", title: "Add a bookmark"},
	"add_pin":                    {id: "Fn010E", title: "Pin a message"},
	"add_reaction":               {id: "Fn010S", title: "Add a reaction to a message"},
	"add_user_to_usergroup":      {id: "Fn010B", title: "Add people to a user group"},
	"archive_channel":            {id: "Fn0109", title: "Archive a channel"},
	"canvas_copy":                {id: "Fn011L", title: "Copy a canvas"},
	"canvas_create":              {id: "Fn011G", title: "Create a canvas"},
	"canvas_update_content":      {id: "Fn011W", title: "Update a canvas"},
	"channel_canvas_create":      {id: "Fn011H", title: "Create channel canvas"},
	"create_channel":             {id: "Fn0106", title: "Create a channel"},
	"create_usergroup":           {id: "Fn010A", title: "Create a user group"},
	"delay":                      {id: "Fn0108", title: "Delay this workflow"},
	"invite_user_to_channel":     {id: "Fn0107", title: "Add people to a channel"},
	"open_form":                  {id: "Fn010N", title: "Collect info in a form"},
	"remove_reaction":            {id: "Fn010T", title: "Remove a reaction from a message"},
	"remove_user_from_usergroup": {id: "Fn010H", title: "Remove someone from a user group"},
	"reply_in_thread":            {id: "Fn010P", title: "Reply to a message in thread", gives: []string{"channel_id", "message_ts"}},
	"send_dm":                    {id: "Fn010M", title: "Send a message to a person", inputs: []string{"user_id"}, gives: []string{"channel_id", "message_ts"}},
	"send_ephemeral_message": {id: "Fn010F", title: `Send an "only visible to you" message`, inputs: []string{"user_id", "channel_id"},
		gives: []string{"message_ts"}},
	"send_message":           {id: "Fn0102", title: "Send a message to a channel", inputs: []string{"channel_id"}, gives: []string{"channel_id", "message_ts"}},
	"share_canvas":           {id: "Fn011X", title: "Share a canvas"},
	"share_canvas_in_thread": {id: "Fn011Y", title: "Share canvas in thread"},
	"update_channel_topic":   {id: "Fn0105", title: "Update the channel topic"},
}

// pendingOutcome is how a step that waits for someone to fill in a form says
// so as it begins waiting, before it ends.
const pendingOutcome = "Pending User Action"

// slackFunctionLineOf is how the activity names one of the built-in functions;
// one it doesn't know is named by its reference.
func slackFunctionLineOf(name, reference string) slackFunctionLine {
	if line, ok := slackFunctionLines[name]; ok {
		return line
	}
	return slackFunctionLine{id: reference, title: name}
}

// stepGave is what a step of one of the built-in functions gave, of what its
// lines say: a value it gave by that name, else the one within the message it
// wrote.
func stepGave(vars workflowdoc.Vars, step string, names []string) map[string]any {
	gave := map[string]any{}
	written, _ := vars[step+".message_context"].Is.(map[string]any)
	for _, name := range names {
		if value, ok := vars[step+"."+name]; ok && value.Is != nil {
			gave[name] = value.Is
		} else if value, ok := written[name]; ok {
			gave[name] = value
		}
	}
	return gave
}

// slackFunctionPayload is what a line of one of the built-in functions begun or
// ended says.
func slackFunctionPayload(now *stepping, ended bool, why string) map[string]any {
	payload := map[string]any{"function_name": now.Name, "function_type": "Slack", "function_execution_id": now.Exec}
	if !ended {
		payload["function_id"] = now.Function
	}
	if why != "" {
		payload["error"] = why
	}
	return payload
}
