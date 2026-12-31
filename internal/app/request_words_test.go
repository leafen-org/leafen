package app

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestARequestsWordsAreReadAsItsHandlerReadsThem(t *testing.T) {
	for _, one := range []struct{ kind, body, field, value string }{
		{"application/json", `{"canvas_id":"\u0046ABC","in":[{"url":"https:\/\/a.test"}]}`, "/canvas_id", "FABC"},
		{"application/json", `{"in":[{"url":"https:\/\/a.test"}]}`, "/in/0/url", "https://a.test"},
		{"application/json", `{"a":"x","a":"y"}`, "/a", "y"},
		{"application/x-www-form-urlencoded", `blocks=%5B%7B%22url%22%3A%22https%3A%2F%2Fa.test%22%7D%5D`, "/blocks/0/url", "https://a.test"},
		{"multipart/form-data; boundary=x", "--x\r\nContent-Disposition: form-data; name=\"id\"\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n=46ABC\r\n--x--", "/id", "FABC"},
		{"multipart/related; boundary=x", "--x\r\nContent-Type: application/json\r\n\r\n{\"name\":\"a\"}\r\n--x\r\nContent-Type: text/html\r\n\r\n<a>\r\n--x--", "//name", "a"},
		{"", `{"id":"FABC"}`, "/id", "FABC"},
		{"application/json", `{"to":{"kim@a.test":"view"}}`, "/to/kim@a.test", "kim@a.test"},
	} {
		request := httptest.NewRequest("POST", "/x?q=1", strings.NewReader(one.body))
		request.Header.Set("Content-Type", one.kind)
		words, read, err := requestWords(request)
		if err != nil || !read || !slices.Contains(words, requestWord{one.field, one.value}) || !slices.Contains(words, requestWord{"?q", "1"}) {
			t.Errorf("%s %q: %v %v %v", one.kind, one.body, words, read, err)
		}
	}
	for _, one := range [][2]string{{"application/json", `{"id":`}, {"multipart/form-data; boundary=x", "--x\r\nnothing"}, {"application/x-www-form-urlencoded", "a=%zz"}} {
		request := httptest.NewRequest("POST", "/x", strings.NewReader(one[1]))
		request.Header.Set("Content-Type", one[0])
		if _, read, err := requestWords(request); read || err != nil {
			t.Errorf("%v is read whole: %v", one, err)
		}
	}
}

// A name as long as the request, or arrays as deep, are where each of its words
// is: they are said within what the request is long, and the rest is in no
// field that stays as words.
func TestWhereARequestsWordsAreTakesNoMoreThanItIsLong(t *testing.T) {
	many := strings.Repeat(`"b",`, 1<<16) + `"[{\"type\":\"text\",\"value\":\"https://a.test\"}]"`
	for _, body := range []string{`{"` + strings.Repeat("a", 1<<18) + `":[` + many + `]}`, strings.Repeat("[", 9_000) + many + strings.Repeat("]", 9_000)} {
		request := httptest.NewRequest("POST", "/x", strings.NewReader(body))
		words, read, err := requestWords(request)
		said := 0
		for _, word := range words {
			said += len(word.Field)
		}
		if err != nil || !read || len(words) < 1<<16 || said > 2*whereSaid*len(body) {
			t.Errorf("%d words of %d letters are said to be where %d letters tell: %v %v", len(words), len(body), said, read, err)
		}
		if last := words[len(words)-1]; last.Value != "https://a.test" || (doorWay{content: true}).stays(kindsSaid(words), last) {
			t.Errorf("%v stays as words", last)
		}
	}
}
