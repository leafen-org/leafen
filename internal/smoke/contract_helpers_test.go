package smoke

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// contractServer is a server started on an empty folder, set up by
// commands, with an agent connected as its first administrator: what the
// contract tests call, as an agent's API and MCP calls do.
type contractServer struct {
	*server
	program, dir string
	door         int

	key, mcpURL, workspaceID string
}

// everyService has a server run every service from its start, as a new one
// begins with the pages alone.
const everyService = "LEAFEN_SERVICES=pages,messenger,drive,office"

// startContractServer starts one for the test, with env (NAME=value) added
// to the server's environment, stopped when the test ends.
func startContractServer(t *testing.T, env ...string) *contractServer {
	t.Helper()
	c := &contractServer{program: program(t), dir: filepath.Join(t.TempDir(), "data")}
	port, door := ports(t)
	c.door = door
	if err := os.Mkdir(c.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	c.server = serve(t, t, c.program, c.dir, port, door, env...)
	asked := leafen(t, c.program, c.dir, door, "setup", "start", "--name", "Contract Tester", "--language", "en")
	confirmation := regexp.MustCompile(`--confirmation ([A-Za-z0-9_-]+)`).FindStringSubmatch(asked)
	if confirmation == nil {
		t.Fatalf("setup start gave no confirmation:\n%s", asked)
	}
	leafen(t, c.program, c.dir, door,
		"setup", "start", "--name", "Contract Tester", "--language", "en", "--confirmation", confirmation[1])
	var connected struct {
		Status       string   `json:"status"`
		Key          string   `json:"key"`
		MCPURL       string   `json:"mcpUrl"`
		WorkspaceIDs []string `json:"workspaceIds"`
	}
	args := []string{"connect", "--name", "Leafen contract test", "--approved", "--json"}
	for attempt := 1; ; attempt++ {
		// Just after the first run its workspace may still be being listed,
		// which the command says rather than waiting long.
		out, err := tryLeafen(c.program, c.dir, door, args...)
		if err != nil && strings.Contains(err.Error(), "still being listed") && attempt < 10 {
			time.Sleep(time.Second)
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		readJSON(t, out, &connected, args...)
		break
	}
	if connected.Status != "connected" || connected.Key == "" || len(connected.WorkspaceIDs) != 1 {
		t.Fatalf("connect --approved answered status %q with %d workspaces (a key given: %t)",
			connected.Status, len(connected.WorkspaceIDs), connected.Key != "")
	}
	c.key, c.mcpURL, c.workspaceID = connected.Key, connected.MCPURL, connected.WorkspaceIDs[0]
	return c
}

// connectMCPAs connects to an MCP address with a key, asking for the given
// protocol version ("" for the client's newest).
func connectMCPAs(t *testing.T, address, key, version string) *mcp.ClientSession {
	t.Helper()
	return connectMCPFor(t, t, address, key, version)
}

// connectMCPFor is connectMCPAs for a session that stays open until owner,
// a test around t, ends.
func connectMCPFor(t, owner *testing.T, address, key, version string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "leafen-contract-test", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:             address,
		HTTPClient:           &http.Client{Transport: bearer{key: key, next: http.DefaultTransport}, Timeout: requestWait},
		DisableStandaloneSSE: true,
	}, &mcp.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		t.Fatalf("connecting to %s: %v", address, err)
	}
	owner.Cleanup(func() { _ = session.Close() })
	return session
}

// listedTool is a tool as tools/list gives it: its name, the inputs it
// requires, and the schema its answers keep to.
type listedTool struct {
	Name     string
	Required []string
	Output   *jsonschema.Resolved
}

// listTools reads a session's whole tool list, page after page.
func listTools(t *testing.T, session *mcp.ClientSession) []listedTool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	tools := []listedTool{}
	for tool, err := range session.Tools(ctx, nil) {
		if err != nil {
			t.Fatal(err)
		}
		var input struct {
			Type     string   `json:"type"`
			Required []string `json:"required"`
		}
		decodeAs(t, tool.InputSchema, &input, tool.Name+"'s input schema")
		if input.Type != "object" {
			t.Fatalf("%s's input schema is of type %q, not an object", tool.Name, input.Type)
		}
		listed := listedTool{Name: tool.Name, Required: input.Required}
		if listed.Required == nil {
			listed.Required = []string{}
		}
		if tool.OutputSchema != nil {
			var schema jsonschema.Schema
			decodeAs(t, tool.OutputSchema, &schema, tool.Name+"'s output schema")
			resolved, err := schema.Resolve(nil)
			if err != nil {
				t.Fatalf("%s's output schema doesn't resolve: %v", tool.Name, err)
			}
			listed.Output = resolved
		}
		tools = append(tools, listed)
	}
	return tools
}

// decodeAs reads a value an SDK type holds as any into into, by its JSON.
func decodeAs(t *testing.T, value, into any, what string) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatalf("%s: %v: %.300s", what, err, raw)
	}
}

// callTool calls a tool and answers its result; a call the protocol refuses
// fails the step.
func callTool(t *testing.T, session *mcp.ClientSession, name string, arguments map[string]any) *mcp.CallToolResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return result
}

// toolAnswer is a call's answer, which must be no refusal, read into into
// (nil to leave it), after checking it keeps to the tool's output schema.
func toolAnswer(t *testing.T, tools map[string]listedTool, result *mcp.CallToolResult, name string, into any) {
	t.Helper()
	if result.IsError {
		t.Fatalf("%s refused: %s", name, toolText(result))
	}
	if result.StructuredContent == nil {
		t.Fatalf("%s answered no structured content: %s", name, toolText(result))
	}
	var instance any
	decodeAs(t, result.StructuredContent, &instance, name+"'s answer")
	if listed, ok := tools[name]; ok && listed.Output != nil {
		if err := listed.Output.Validate(instance); err != nil {
			t.Fatalf("%s's answer doesn't keep to its output schema: %v", name, err)
		}
	}
	if into != nil {
		decodeAs(t, result.StructuredContent, into, name+"'s answer")
	}
}

// leafenRefusal is how Leafen's own refusals read: the code, a colon, and
// what to change.
var leafenRefusal = regexp.MustCompile(`^(LEAFEN_[A-Z0-9_]+): \S`)

// toolRefusal is a call's refusal, which must be one: an error result with
// one text, answered as the text.
func toolRefusal(t *testing.T, result *mcp.CallToolResult, name string) string {
	t.Helper()
	if !result.IsError {
		t.Fatalf("%s answered rather than refused: %s", name, toolText(result))
	}
	if len(result.Content) != 1 {
		t.Fatalf("%s refused with %d contents, not one text", name, len(result.Content))
	}
	text := toolText(result)
	if strings.TrimSpace(text) == "" {
		t.Fatalf("%s refused without saying why", name)
	}
	return text
}

// refusalCode is a Leafen refusal's code, failing the step when the text
// isn't one.
func refusalCode(t *testing.T, text, name string) string {
	t.Helper()
	found := leafenRefusal.FindStringSubmatch(text)
	if found == nil {
		t.Fatalf("%s's refusal isn't \"LEAFEN_…: what to change\": %q", name, text)
	}
	return found[1]
}

// apiAnswer is one raw HTTP answer.
type apiAnswer struct {
	status int
	header http.Header
	body   []byte
}

// send sends one request as it is, its body raw (nil for none), with the
// key as its bearer when there is one.
func send(t *testing.T, method, url, key string, body []byte) apiAnswer {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), requestWait)
	defer cancel()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(response.Body, 1<<22))
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	return apiAnswer{status: response.StatusCode, header: response.Header, body: raw}
}

// jsonBody is a request body as JSON.
func jsonBody(t *testing.T, body any) []byte {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// apiRefusalBody is the one shape every refused API request is answered in.
type apiRefusalBody struct {
	Error struct {
		Code      string `json:"code"`
		Message   string `json:"message"`
		Reference string `json:"reference"`
		Target    *struct {
			Kind string `json:"kind"`
			ID   string `json:"id"`
		} `json:"target"`
		Fields []struct {
			Name    string `json:"name"`
			Problem string `json:"problem"`
		} `json:"fields"`
	} `json:"error"`
}

var (
	apiErrorCode      = regexp.MustCompile(`^LEAFEN_[A-Z0-9_]+$`)
	apiErrorReference = regexp.MustCompile(`^LF-[0-9A-Za-z-]+$`)
)

// refusalOf reads an answer as a refusal with the status wanted, failing
// the step unless it is one in the API's error shape: JSON, a LEAFEN_ code,
// words, and a reference to quote.
func refusalOf(t *testing.T, answer apiAnswer, what string, status int) apiRefusalBody {
	t.Helper()
	var refusal apiRefusalBody
	if answer.status != status {
		t.Fatalf("%s answered %d, not %d: %.300s", what, answer.status, status, answer.body)
	}
	// A refusal where one Leafen asks another says what kind of JSON it is.
	kind, _, err := mime.ParseMediaType(answer.header.Get("Content-Type"))
	if err != nil || kind != "application/json" && !(strings.HasPrefix(kind, "application/") && strings.HasSuffix(kind, "+json")) {
		t.Fatalf("%s answered its refusal as %q, not JSON", what, answer.header.Get("Content-Type"))
	}
	if err := json.Unmarshal(answer.body, &refusal); err != nil {
		t.Fatalf("%s answered %d with no JSON: %v: %.300s", what, answer.status, err, answer.body)
	}
	if !apiErrorCode.MatchString(refusal.Error.Code) || strings.TrimSpace(refusal.Error.Message) == "" ||
		!apiErrorReference.MatchString(refusal.Error.Reference) {
		t.Fatalf("%s's refusal isn't {error: {code: LEAFEN_…, message, reference: LF-…}}: %.300s", what, answer.body)
	}
	return refusal
}

// contractFile is one of the published wire contracts in contracts/.
type contractFile struct {
	Operations []struct {
		Method string `json:"method"`
		Path   string `json:"path"`
	} `json:"operations"`
	Errors  json.RawMessage `json:"errors"`
	Records json.RawMessage `json:"records"`
	Bounds  json.RawMessage `json:"bounds"`
}

// readContract reads contracts/<name>-wire.json from this checkout.
func readContract(t *testing.T, name string) contractFile {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "contracts", name+"-wire.json"))
	if err != nil {
		t.Fatal(err)
	}
	var contract contractFile
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("contracts/%s-wire.json: %v", name, err)
	}
	return contract
}

// errorCodes are the codes a contract says its operations refuse with,
// given as a list of named values or as a map of names to values.
func (c contractFile) errorCodes(t *testing.T) []string {
	t.Helper()
	codes := []string{}
	var listed []struct {
		Value string `json:"value"`
	}
	var named map[string]string
	switch {
	case json.Unmarshal(c.Errors, &listed) == nil:
		for _, each := range listed {
			codes = append(codes, each.Value)
		}
	case json.Unmarshal(c.Errors, &named) == nil:
		for _, value := range named {
			codes = append(codes, value)
		}
	default:
		t.Fatalf("a contract's errors read as neither a list nor a map: %.200s", c.Errors)
	}
	return codes
}

// requiredFields are the fields a contract's record always holds.
func (c contractFile) requiredFields(t *testing.T, record string) []string {
	t.Helper()
	var records []struct {
		GoName string `json:"goName"`
		Fields []struct {
			JSONName string `json:"jsonName"`
			Optional bool   `json:"optional"`
		} `json:"fields"`
	}
	if err := json.Unmarshal(c.Records, &records); err != nil {
		t.Fatalf("a contract's records: %v", err)
	}
	for _, each := range records {
		if each.GoName != record {
			continue
		}
		fields := []string{}
		for _, field := range each.Fields {
			if !field.Optional {
				fields = append(fields, field.JSONName)
			}
		}
		return fields
	}
	t.Fatalf("the contract has no record %s", record)
	return nil
}

// holdsFields fails the step unless a JSON object answer has every field named.
func holdsFields(t *testing.T, raw []byte, fields []string, what string) {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatalf("%s answered no JSON object: %v: %.300s", what, err, raw)
	}
	for _, field := range fields {
		if _, ok := object[field]; !ok {
			t.Fatalf("%s's answer has no %s, which its contract names: %.300s", what, field, raw)
		}
	}
}

// madeUpID is a new random UUID, an ID nothing on the server has.
func madeUpID(t *testing.T) string {
	t.Helper()
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		t.Fatal(err)
	}
	raw[6] = raw[6]&0x0f | 0x40
	raw[8] = raw[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:16])
}
