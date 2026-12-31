package bringin

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestAnAddressThatLeadsOutIsToldHoweverItIsWritten(t *testing.T) {
	for _, value := range []string{
		"http://a.test", "https://a.test", "HTTPS://A.TEST", " \n\thttps://a.test", "\u200b\ufeffhttps://a.test", "ht\ntps://a.test", "h\u200bttps://a.test", "//a.test/x", `\\a.test\x`, `/\a.test`, `\/a.test`,
		"/\t/a.test", "ws://a.test", "wss://a.test", "ftp://a.test", "file:///etc/passwd", "blob:https://a.test/1", "data:text/html,<p>", "javascript:alert(1)", "java\nscript:alert(1)", "vbscript:x",
		"%68ttp://a.test", "%68%74%74%70%73%3a//a.test", "%2568ttps://a.test", "%2f%2fa.test", "https:a.test", "\u00a0https://a.test", "\u3164https://a.test",
		"url(https://a.test/1.png)", "linear-gradient(red, blue), url( '//a.test' )", "image-set(\"https://a.test\" 1x)",
		`linear-gradient(red, red), \75rl(https://a.test/1.png)`, `linear-gradient(red, red), u\00006C("https://a.test"), \55 \52 \4c (https://a.test)`, `url("\68ttps://a.test")`, `url("\2f\2f a.test")`,
		`url(h\ttps://a.test)`, `url("ht\9 tps://a.test")`, "url(\"ht\\\r\ntps://a.test\")", `url("/\\a.test")`, `url("\20 https://a.test")`, `url(\68\74\74\70\73\3a\2f\2f\61.test)`,
		`image-set(/*x*/"https://a.test" 1x)`, `image-set(linear-gradient(red, red) 1x, "https://a.test" 2x)`, `url(/*), url("https://a.test"), url(*/x)`,
		"/api/leafen/v1/outside-image?url=https%3A%2F%2Fa.test%2F1.png", "/api/leafen/v1/outside-image?url=//a.test", "?next=https://a.test",
	} {
		if !Outside(value) {
			t.Errorf("%q isn't taken to lead out", value)
		}
	}
	for _, value := range []string{
		"", "/pages/one", "/files/one/two.png?size=2", "#here", "a.png", "leafen-file:one", "hello", "see https://a.test", "https", "httpsx", "100%", "50% off", "icon:star", "📄", "red", "url(#clip)",
		"a/b//c", "what? url=https://a.test", "mailto:a@example.test", "linear-gradient(135deg, #84fab0 0%, #8fd3f4 100%)", `\frac{a}{b}(c)`, `C:\75rl`, `\`, `x\`, `\77777777(`,
	} {
		if Outside(value) {
			t.Errorf("%q is taken to lead out", value)
		}
	}
}

func decoded(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestAnAddressIsShutUnlessItsFieldWaitsToBePressed(t *testing.T) {
	block := `{"type":"callout","text":"https://text.test","richText":[{"text":"a","link":"https://link.test","href":"https://href.test","icon":"https://icon.test"}],
		"url":"https://url.test","neverHeardOf":{"0":["x","https://zero.test"]},"text2":"//two.test","style":{"background":"url(https://style.test)"},
		"settings":"{\"src\":\"https://inside.test\",\"text\":\"https://pressed.test\"}","n":1,"on":true,"none":null,"own":"/files/1.png"}`
	value := decoded(t, block)
	before, _ := json.Marshal(value)
	found := []string{}
	take := func(path []string, address string) any {
		found = append(found, strings.Join(path, ".")+" "+address)
		return map[string]any{"held": fmt.Sprint(len(found))}
	}
	shut := Shut(value, nil, take)
	want := []string{"neverHeardOf.0.1 https://zero.test", "richText.0.icon https://icon.test", "settings.src https://inside.test", "style.background url(https://style.test)",
		"text2 //two.test", "url https://url.test"}
	if !slices.Equal(found, want) {
		t.Fatalf("found\n%s\nnot\n%s", strings.Join(found, "\n"), strings.Join(want, "\n"))
	}
	if after, _ := json.Marshal(value); string(after) != string(before) {
		t.Fatal("the value itself was changed")
	}
	written, _ := json.Marshal(shut)
	for _, stays := range []string{"https://text.test", "https://link.test", "https://href.test", "https://pressed.test", "/files/1.png"} {
		if !strings.Contains(string(written), stays) {
			t.Errorf("%s, which waits to be pressed, was taken", stays)
		}
	}
	for _, gone := range []string{"zero.test", "icon.test", "inside.test", "style.test", "two.test", "url.test"} {
		if strings.Contains(string(written), gone) {
			t.Errorf("%s stays", gone)
		}
	}
	// What only the kind of block tells is the caller's to say.
	found = found[:0]
	Shut(value, func(path []string) bool { return slices.Equal(path, []string{"url"}) }, take)
	if slices.ContainsFunc(found, func(one string) bool { return strings.HasPrefix(one, "url ") }) {
		t.Error("a field said to be pressed was shut")
	}
	// Nothing to shut, nothing made.
	plain := decoded(t, `{"a":["b",{"text":"https://a.test"}],"c":"{\"d\":1}"}`)
	if same := Shut(plain, nil, take); !reflect.DeepEqual(same, plain) {
		t.Errorf("%v became %v", plain, same)
	}
}

// In a field for addresses alone, a host needs nothing before it to be one: the
// screens and the server put https:// there. Words are words in theirs.
func TestAFieldForAddressesHoldsNothingElse(t *testing.T) {
	taken := func(value string) (fields []string) {
		Shut(decoded(t, value), nil, func(path []string, _ string) any { fields = append(fields, path[0]); return nil })
		return fields
	}
	for _, address := range []string{"a.test/x.png", "a.test:443/x", " a.test", "3405803777/x", "a。test", "바깥.한국", "ms-msdt:/id", "skype:someone"} {
		if fields := taken(`{"url":` + fmt.Sprintf("%q", address) + `}`); len(fields) != 1 {
			t.Errorf("%q is no address where addresses stand", address)
		}
	}
	for _, own := range []string{"", "/files/1.png", "#here", "leafen-archive://files/one", "checkmark-square:lightgray"} {
		if fields := taken(`{"url":` + fmt.Sprintf("%q", own) + `}`); len(fields) != 0 {
			t.Errorf("our own %q is taken for one outside", own)
		}
	}
	if fields := taken(`{"src":"/api/leafen/v1/outside-image?url=a.test"}`); len(fields) != 1 {
		t.Error("the server's own way outside is let by")
	}
	if fields := taken(`{"title":"https://a.test","name":"https://a.test","description":"https://a.test","caption":"https://a.test","label":"https://a.test","option":"a.test","icon":"https://a.test"}`); !slices.Equal(fields, []string{"icon"}) {
		t.Errorf("the words of %v go with the address", fields)
	}
	for _, words := range []string{"data: 세 가지", "// 여기부터", "//", "file: 안내", "https:", "http: 이야기"} {
		if Outside(words) {
			t.Errorf("%q is taken for an address", words)
		}
	}
	for _, page := range []string{"data: text/html,<p>", "javascript: alert(1)", "////a.test"} {
		if !Outside(page) {
			t.Errorf("%q isn't taken to lead out", page)
		}
	}
}

func TestWhatIsNotDecodedYetIsShutToo(t *testing.T) {
	take := func([]string, string) any { return "" }
	type mine struct {
		Src  string `json:"src"`
		Text string `json:"text"`
	}
	for name, value := range map[string]any{
		"raw JSON": json.RawMessage(`{"src":"https://a.test","text":"https://b.test"}`), "a list of texts": []string{"https://a.test"}, "a struct": mine{"https://a.test", "https://b.test"},
		"a map of texts": map[string]string{"src": "https://a.test"}, "a pointer": &mine{Src: "https://a.test"}, "raw text": json.RawMessage(`"https://a.test"`),
	} {
		written, err := json.Marshal(Shut(map[string]any{"a": value}, nil, take))
		if err != nil || strings.Contains(string(written), "//a.test") {
			t.Errorf("%s stays: %s, %v", name, written, err)
		}
	}
	// A list in a pressed field is in that field; a name that is a number is a field.
	written, _ := json.Marshal(Shut(decoded(t, `{"text":["https://a.test"],"link":{"0":"https://b.test"}}`), nil, take))
	if string(written) != `{"link":{"0":""},"text":["https://a.test"]}` {
		t.Errorf("%s", written)
	}
}
