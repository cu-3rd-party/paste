package integration

import (
	"net/http"
	"strings"
	"testing"

	todo_model "github.com/pxc1984/template-go-htmx/models/todo"
	"github.com/pxc1984/template-go-htmx/models/unittest"
	"github.com/pxc1984/template-go-htmx/tests"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTodoList(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, NewRequest(t, "GET", "/"), http.StatusOK)
	doc := NewHTMLParser(t, resp.Body)
	assert.Equal(t, 3, doc.Find("#todo-list .todo-item").Length())
	assert.Equal(t, "2", doc.Find("#todo-counts").AttrOr("data-active", ""))

	resp = MakeRequest(t, NewRequest(t, "GET", "/?filter=done"), http.StatusOK)
	doc = NewHTMLParser(t, resp.Body)
	assert.Equal(t, 1, doc.Find("#todo-list .todo-item").Length())
	doc.AssertElement(t, "#todo-2", true)
}

func TestTodoCreate(t *testing.T) {
	t.Run("form post redirects", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		req := NewRequestWithValues(t, "POST", "/todos", map[string]string{"title": "  plain form  "})
		resp := MakeRequest(t, req, http.StatusSeeOther)
		assert.Equal(t, "/", resp.Header().Get("Location"))
		unittest.AssertExistsAndLoadBean(t, &todo_model.Todo{Title: "plain form"})
	})

	t.Run("htmx returns item and oob counters", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		req := AsHTMX(NewRequestWithValues(t, "POST", "/todos", map[string]string{"title": "via htmx"}))
		resp := MakeRequest(t, req, http.StatusOK)
		doc := NewHTMLParser(t, resp.Body)
		assert.Equal(t, "via htmx", strings.TrimSpace(doc.Find("li.todo-item .todo-title").Text()))
		assert.Equal(t, "true", doc.Find("#todo-counts").AttrOr("hx-swap-oob", ""))
		assert.Equal(t, "3", doc.Find("#todo-counts").AttrOr("data-active", ""))
		unittest.AssertCount(t, &todo_model.Todo{}, 4)
	})

	t.Run("empty title is rejected", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		req := AsHTMX(NewRequestWithValues(t, "POST", "/todos", map[string]string{"title": "   "}))
		resp := MakeRequest(t, req, http.StatusUnprocessableEntity)
		assert.Contains(t, resp.Body.String(), "title is required")
		unittest.AssertCount(t, &todo_model.Todo{}, 3)
	})

	t.Run("cross-origin post is rejected", func(t *testing.T) {
		tests.PrepareTestEnv(t)
		req := NewRequestWithValues(t, "POST", "/todos", map[string]string{"title": "csrf"})
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		MakeRequest(t, req, http.StatusForbidden)
		unittest.AssertNotExistsBean(t, &todo_model.Todo{Title: "csrf"})
	})
}

func TestTodoToggle(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, AsHTMX(NewRequestWithValues(t, "POST", "/todos/1/toggle", nil)), http.StatusOK)
	doc := NewHTMLParser(t, resp.Body)
	assert.Equal(t, "true", doc.Find("#todo-1").AttrOr("data-done", ""))
	assert.True(t, unittest.AssertExistsAndLoadBean(t, &todo_model.Todo{ID: 1}).Done)

	// under the "active" filter the now-done row disappears
	req := AsHTMX(NewRequestWithValues(t, "POST", "/todos/3/toggle", map[string]string{"filter": "active"}))
	doc = NewHTMLParser(t, MakeRequest(t, req, http.StatusOK).Body)
	doc.AssertElement(t, "#todo-3", false)
	doc.AssertElement(t, "#todo-counts", true)

	MakeRequest(t, AsHTMX(NewRequestWithValues(t, "POST", "/todos/999/toggle", nil)), http.StatusNotFound)
}

func TestTodoEdit(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, AsHTMX(NewRequest(t, "GET", "/todos/1/edit")), http.StatusOK)
	doc := NewHTMLParser(t, resp.Body)
	assert.Equal(t, "Buy milk", doc.Find("#todo-1 input[name=title]").AttrOr("value", ""))

	req := AsHTMX(NewRequestWithValues(t, "POST", "/todos/1/edit", map[string]string{"title": "Buy oat milk"}))
	doc = NewHTMLParser(t, MakeRequest(t, req, http.StatusOK).Body)
	assert.Equal(t, "Buy oat milk", strings.TrimSpace(doc.Find("#todo-1 .todo-title").Text()))
	unittest.AssertExistsAndLoadBean(t, &todo_model.Todo{ID: 1, Title: "Buy oat milk"})
}

func TestTodoDelete(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, AsHTMX(NewRequestWithValues(t, "POST", "/todos/1/delete", nil)), http.StatusOK)
	doc := NewHTMLParser(t, resp.Body)
	doc.AssertElement(t, "li", false)
	unittest.AssertNotExistsBean(t, &todo_model.Todo{ID: 1})

	MakeRequest(t, NewRequestWithValues(t, "POST", "/todos/1/delete", nil), http.StatusNotFound)
}

func TestTodoClearDone(t *testing.T) {
	tests.PrepareTestEnv(t)

	resp := MakeRequest(t, AsHTMX(NewRequestWithValues(t, "POST", "/todos/clear-done", nil)), http.StatusNoContent)
	assert.Equal(t, "/", resp.Header().Get("HX-Redirect"))
	counts, err := todo_model.Count(t.Context())
	require.NoError(t, err)
	assert.Equal(t, todo_model.Counts{Total: 2, Active: 2}, counts)
}

func TestHealthz(t *testing.T) {
	resp := MakeRequest(t, NewRequest(t, "GET", "/api/healthz"), http.StatusOK)
	assert.Equal(t, "ok", resp.Body.String())
}
