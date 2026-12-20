package integration

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	paste_model "git.cu3rd.ru/cu3rd/paste/models/paste"
	"git.cu3rd.ru/cu3rd/paste/models/unittest"
	"git.cu3rd.ru/cu3rd/paste/modules/setting"
	"git.cu3rd.ru/cu3rd/paste/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	owner1 = "owner-secret-1" // owns GoCode23 and Expired3
	owner2 = "owner-secret-2" // owns BinFile2 and PageHtml
)

// multipartRequest builds POST / the way a browser form or curl -F does.
func multipartRequest(t testing.TB, fields map[string]string, fileName string, file []byte) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for k, v := range fields {
		require.NoError(t, w.WriteField(k, v))
	}
	if file != nil {
		fw, err := w.CreateFormFile("file", fileName)
		require.NoError(t, err)
		_, _ = fw.Write(file)
	}
	require.NoError(t, w.Close())
	req := NewRequestWithBody(t, "POST", "/", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

func asBrowser(req *http.Request) *http.Request {
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	return req
}

func withOwner(req *http.Request, secret string) *http.Request {
	req.AddCookie(&http.Cookie{Name: "paste_owner", Value: secret})
	return req
}

func cookieValue(resp *http.Response, name string) string {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c.Value
		}
	}
	return ""
}

func TestNewPage(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK)
	doc := NewHTMLParser(t, resp.Body)
	doc.AssertElement(t, `form[enctype="multipart/form-data"] textarea[name=content]`, true)
	doc.AssertElement(t, "#paste-list", false)

	resp = MakeRequest(t, withOwner(NewRequest(t, "GET", "/"), owner1), http.StatusOK)
	doc = NewHTMLParser(t, resp.Body)
	assert.Equal(t, 1, doc.Find("#paste-list .paste-item").Length(), "expired pastes are not listed")
	doc.AssertElement(t, "#paste-GoCode23", true)
}

func TestCreateFromBrowser(t *testing.T) {
	tests.PrepareTestEnv(t)

	req := asBrowser(multipartRequest(t, map[string]string{"content": "SELECT 1;\n", "name": "q.rs", "expires": "1h"}, "", []byte{}))
	resp := MakeRequest(t, req, http.StatusSeeOther).Result()
	secret := cookieValue(resp, "paste_owner")
	require.NotEmpty(t, secret, "the browser gets an owner cookie")

	slug := strings.TrimPrefix(resp.Header.Get("Location"), "/")
	p := unittest.AssertExistsAndLoadBean(t, &paste_model.Paste{Slug: slug})
	assert.Equal(t, "q.rs", p.Name)
	assert.Equal(t, "Rust", p.Language)

	page := MakeRequest(t, withOwner(NewRequest(t, "GET", "/"+slug), secret), http.StatusOK)
	doc := NewHTMLParser(t, page.Body)
	assert.Contains(t, doc.Find(".paste-code").Text(), "SELECT")
	doc.AssertElement(t, `form[action="/`+slug+`/delete"]`, true)
}

func TestCreateKeepsExistingOwner(t *testing.T) {
	tests.PrepareTestEnv(t)

	req := withOwner(asBrowser(multipartRequest(t, map[string]string{"content": "x"}, "", nil)), owner1)
	MakeRequest(t, req, http.StatusSeeOther)

	resp := MakeRequest(t, withOwner(NewRequest(t, "GET", "/"), owner1), http.StatusOK)
	assert.Equal(t, 2, NewHTMLParser(t, resp.Body).Find("#paste-list .paste-item").Length())
}

func TestCreateFromCurl(t *testing.T) {
	tests.PrepareTestEnv(t)

	req := multipartRequest(t, map[string]string{"expires": "1d"}, "/home/me/notes.md", []byte("# hi\n"))
	req.Header.Del("Sec-Fetch-Site") // curl sends no fetch metadata
	req.Header.Set("Accept", "*/*")
	req.Host = "paste.example"
	req.Header.Set("X-Forwarded-Proto", "https")
	resp := MakeRequest(t, req, http.StatusCreated)

	url := strings.TrimSpace(resp.Body.String())
	require.True(t, strings.HasPrefix(url, "https://paste.example/"), url)
	slug := strings.TrimPrefix(url, "https://paste.example/")
	p := unittest.AssertExistsAndLoadBean(t, &paste_model.Paste{Slug: slug})
	assert.Equal(t, "notes.md", p.Name, "the upload's file name, without directories")

	secret := resp.Header().Get("X-Paste-Owner")
	require.NotEmpty(t, secret)
	del := NewRequestWithValues(t, "POST", "/"+slug+"/delete", map[string]string{"owner": secret})
	del.Header.Del("Sec-Fetch-Site")
	MakeRequest(t, del, http.StatusOK)
	unittest.AssertNotExistsBean(t, &paste_model.Paste{Slug: slug})
}

func TestCreateURLEncoded(t *testing.T) {
	tests.PrepareTestEnv(t)

	req := NewRequestWithValues(t, "POST", "/", map[string]string{"content": "plain"})
	resp := MakeRequest(t, req, http.StatusCreated)
	assert.Contains(t, resp.Body.String(), "/")
}

func TestCreateErrors(t *testing.T) {
	tests.PrepareTestEnv(t)

	MakeRequest(t, multipartRequest(t, map[string]string{"content": ""}, "", nil), http.StatusUnprocessableEntity)
	MakeRequest(t, multipartRequest(t, map[string]string{"content": "x", "expires": "forever"}, "", nil), http.StatusUnprocessableEntity)

	old := setting.MaxSize
	setting.MaxSize = 1 << 20
	defer func() { setting.MaxSize = old }()

	big := multipartRequest(t, nil, "big.bin", make([]byte, setting.MaxSize+1))
	MakeRequest(t, big, http.StatusRequestEntityTooLarge)

	huge := multipartRequest(t, nil, "huge.bin", make([]byte, setting.MaxSize+128<<10))
	MakeRequest(t, huge, http.StatusRequestEntityTooLarge)

	cross := multipartRequest(t, map[string]string{"content": "x"}, "", nil)
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	MakeRequest(t, cross, http.StatusForbidden)
}

func TestView(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, NewRequest(t, "GET", "/GoCode23"), http.StatusOK)
	doc := NewHTMLParser(t, resp.Body)
	assert.Contains(t, doc.Find(".paste-code").Text(), `println("<hi>")`, "the source is escaped, not interpreted")
	doc.AssertElement(t, ".paste-code .chroma", true)
	doc.AssertElement(t, `form[action="/GoCode23/delete"]`, false)

	resp = MakeRequest(t, NewRequest(t, "GET", "/BinFile2"), http.StatusOK)
	doc = NewHTMLParser(t, resp.Body)
	doc.AssertElement(t, ".paste-code", false)
	doc.AssertElement(t, `a[href="/BinFile2/download"]`, true)

	MakeRequest(t, NewRequest(t, "GET", "/Expired3"), http.StatusNotFound)
	MakeRequest(t, NewRequest(t, "GET", "/Missing1"), http.StatusNotFound)
}

func TestRaw(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, NewRequest(t, "GET", "/GoCode23/raw"), http.StatusOK)
	assert.Equal(t, "text/plain; charset=utf-8", resp.Header().Get("Content-Type"))
	assert.Equal(t, "package main\n\nfunc main() { println(\"<hi>\") }\n", resp.Body.String())
	assert.Equal(t, "nosniff", resp.Header().Get("X-Content-Type-Options"))
	assert.Contains(t, resp.Header().Get("Content-Security-Policy"), "sandbox")
	assert.True(t, strings.HasPrefix(resp.Header().Get("Content-Disposition"), "inline"))

	// HTML never renders on this origin
	resp = MakeRequest(t, NewRequest(t, "GET", "/PageHtml/raw"), http.StatusOK)
	assert.Equal(t, "application/octet-stream", resp.Header().Get("Content-Type"))
	assert.Equal(t, `attachment; filename=page.html`, resp.Header().Get("Content-Disposition"))

	resp = MakeRequest(t, NewRequest(t, "GET", "/GoCode23/download"), http.StatusOK)
	assert.Equal(t, `attachment; filename=main.go`, resp.Header().Get("Content-Disposition"))

	MakeRequest(t, NewRequest(t, "GET", "/Expired3/raw"), http.StatusNotFound)
}

func TestDelete(t *testing.T) {
	t.Run("only the owner", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		MakeRequest(t, NewRequest(t, "POST", "/GoCode23/delete"), http.StatusForbidden)
		MakeRequest(t, withOwner(NewRequest(t, "POST", "/GoCode23/delete"), owner2), http.StatusForbidden)
		unittest.AssertExistsAndLoadBean(t, &paste_model.Paste{Slug: "GoCode23"})
	})

	t.Run("from the list via htmx", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		req := AsHTMX(withOwner(NewRequestWithValues(t, "POST", "/GoCode23/delete", map[string]string{"from": "list"}), owner1))
		resp := MakeRequest(t, req, http.StatusOK)
		assert.Empty(t, resp.Body.String(), "empty body removes the row")
		unittest.AssertNotExistsBean(t, &paste_model.Paste{Slug: "GoCode23"})
		MakeRequest(t, NewRequest(t, "GET", "/GoCode23/raw"), http.StatusNotFound)
	})

	t.Run("from the page without JS", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		req := asBrowser(withOwner(NewRequest(t, "POST", "/GoCode23/delete"), owner1))
		resp := MakeRequest(t, req, http.StatusSeeOther)
		assert.Equal(t, "/", resp.Header().Get("Location"))
	})
}
