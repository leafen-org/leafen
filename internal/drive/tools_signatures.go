package drive

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"leafen.org/leafen/internal/agenttools"
)

// signatureTools are the drive's tools on electronic signatures: asking for
// them on a PDF, how they stand, and ending a request. Signing is the
// person's own: no tool signs for them, it gives their agent the address
// they sign at instead.
func signatureTools() []agenttools.Tool {
	return []agenttools.Tool{
		{
			Name: "drive-get-signatures", Title: "See a PDF's signatures", Reads: true,
			Description: "Reads a PDF's electronic signatures in Leafen Drive: the request it is of — its status, who has signed, who hasn't " +
				"yet and what happened when —, or the fields to sign kept with it. A person who is to sign does it themselves, at " +
				"/drive/file/d/FILE_ID/sign on this server.",
			Input: schema(map[string]any{"fileId": text("The PDF's id.")}, "fileId"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				id, err := fileID(arguments)
				if err != nil {
					return nil, err
				}
				return toolRequest(ctx, signatureGetHTTPMethod, routed(signatureGetPath, id), url.Values{}, nil, "")
			},
		},
		{
			Name: "drive-request-signatures", Title: "Ask people to sign a PDF", RouteAsks: true,
			Description: "Asks up to ten people to sign a PDF electronically in Leafen Drive. A copy of it is made, locked and shared with " +
				"them, and once all have signed, each gets the signed PDF with a page that tells who signed and when. fields say where " +
				"each signs; each signer needs one of type signature. Without fields, those kept with the PDF are used, its signers in " +
				"their order. For a Word document, make a PDF of it first.",
			Input: schema(map[string]any{
				"fileId": text("The PDF's id."),
				"signerEmails": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "minItems": 1, "maxItems": 10,
					"description": "The signers' email addresses, or their ids from drive-find-people."},
				"fields": map[string]any{"type": "array", "maxItems": 200, "description": "The places to fill in, in parts of a page (0 to 1) from its top left corner.",
					"items": schema(map[string]any{
						"signer": map[string]any{"type": "integer", "minimum": 1, "description": "Whose it is: 1 is the first of signerEmails."},
						"type": map[string]any{"type": "string", "enum": []string{"signature", "initials", "name", "text", "date"},
							"description": "What they give there; date is filled in as they sign."},
						"page":   map[string]any{"type": "integer", "minimum": 1, "description": "The page, from 1."},
						"x":      part("Its left edge."),
						"y":      part("Its top edge."),
						"width":  part("Its width; 0.16 if left out."),
						"height": part("Its height; 0.03 if left out."),
						"label":  text("What a text field asks for."),
					}, "signer", "type", "page", "x", "y")},
				"title":    text("The request's name, which its PDF takes; the PDF's own if left out."),
				"message":  text("Words to the signers."),
				"remind":   boolean("Remind those who haven't signed every three days, for nine."),
				"language": map[string]any{"type": "string", "enum": []string{"ko", "en"}, "description": "The language of the page that tells who signed."},
			}, "fileId", "signerEmails"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				in, err := signatureArguments(arguments)
				if err != nil {
					return nil, err
				}
				body := signatureAskWire{Title: in.Title, Message: in.Message, Remind: in.Remind, Language: in.Language, Emails: in.SignerEmails}
				// The drive names the places and gives the zone; the places saved stand where none are given.
				leftOut := []string{"fields.id", "zoneMinutes", "leafenWarnOutside"}
				for _, field := range in.Fields {
					if field.Width == 0 {
						field.Width = 0.16
					}
					if field.Height == 0 {
						field.Height = 0.03
					}
					body.Fields = append(body.Fields, signatureFieldWire{Signer: field.Signer - 1, Type: field.Type, Page: field.Page - 1, Label: field.Label,
						Rect: signatureRectWire{X: field.X, Y: field.Y, W: field.Width, H: field.Height}})
				}
				if len(body.Fields) > 0 {
					body.Signers = in.SignerEmails
				} else {
					leftOut = append(leftOut, "signers", "fields")
				}
				return toolRequest(ctx, signatureRequestHTTPMethod, routed(signatureRequestPath, in.FileID), url.Values{}, without{body, leftOut}, "")
			},
		},
		{
			Name: "drive-end-signature-request", Title: "Cancel or decline a request to sign", RouteAsks: true,
			Description: "Ends a request for signatures in Leafen Drive for everyone: cancel one the person asked for, or decline one they were " +
				"asked to sign. Signatures already given go unused, and the others are told.",
			Input: schema(map[string]any{
				"fileId": text("The id of the request's PDF."),
				"action": map[string]any{"type": "string", "enum": []string{"cancel", "decline"}, "description": "cancel as whoever asked, decline as a signer."},
			}, "fileId", "action"),
			Request: func(ctx context.Context, arguments json.RawMessage) (*http.Request, error) {
				var in struct{ FileID, Action string }
				if err := decode(arguments, &in); err != nil {
					return nil, err
				}
				if in.FileID == "" || (in.Action != "cancel" && in.Action != "decline") {
					return nil, errors.New("give fileId and an action, cancel or decline")
				}
				// Ending a request takes nothing, as an empty object.
				ended := map[string]string{"cancel": signatureCancelPath, "decline": signatureDeclinePath}[in.Action]
				return toolRequest(ctx, http.MethodPost, routed(ended, in.FileID), url.Values{}, struct{}{}, "")
			},
		},
	}
}

// signatureAsked is a request for signatures as an agent writes it: signers
// and pages counted from 1.
type signatureAsked struct {
	FileID, Title, Message, Language string
	SignerEmails                     []string
	Remind                           bool
	Fields                           []struct {
		Signer, Page        int
		Type, Label         string
		X, Y, Width, Height float64
	}
}

func signatureArguments(arguments json.RawMessage) (in signatureAsked, err error) {
	if err = decode(arguments, &in); err != nil {
		return in, err
	}
	if in.FileID == "" || len(in.SignerEmails) == 0 {
		return in, errors.New("give fileId and at least one of signerEmails")
	}
	for _, field := range in.Fields {
		if field.Signer < 1 || field.Signer > len(in.SignerEmails) || field.Page < 1 {
			return in, errors.New("a field's signer counts signerEmails from 1, and its page the PDF's pages from 1")
		}
	}
	return in, nil
}

// part is an argument in parts of a page.
func part(about string) map[string]any {
	return map[string]any{"type": "number", "minimum": 0, "maximum": 1, "description": about}
}
