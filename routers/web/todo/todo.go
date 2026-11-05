// Package todo holds the todo page handlers.
//
// Every mutation works both as a plain HTML form post (redirect back to the
// list) and as an htmx request (respond with the changed fragment plus the
// counters as an out-of-band swap).
package todo

import (
	"net/http"
	"net/url"

	todo_model "github.com/pxc1984/template-go-htmx/models/todo"
	"github.com/pxc1984/template-go-htmx/services/context"
)

const (
	tplList    = "todo/list"
	tplItem    = "todo/item"
	tplEdit    = "todo/edit"
	tplCreated = "todo/created"
	tplChanged = "todo/changed"
)

func filterFromRequest(ctx *context.Context) todo_model.Filter {
	return todo_model.ParseFilter(ctx.Req.URL.Query().Get("filter"))
}

func listURL(filter todo_model.Filter) string {
	if filter == todo_model.FilterAll {
		return "/"
	}
	return "/?filter=" + url.QueryEscape(string(filter))
}

func prepareCounts(ctx *context.Context) bool {
	counts, err := todo_model.Count(ctx.Req.Context())
	if err != nil {
		ctx.ServerError("Count", err)
		return false
	}
	ctx.Data["Counts"] = counts
	return true
}

// List renders the full page: GET /
func List(ctx *context.Context) {
	filter := filterFromRequest(ctx)
	todos, err := todo_model.List(ctx.Req.Context(), filter)
	if err != nil {
		ctx.ServerError("List", err)
		return
	}
	if !prepareCounts(ctx) {
		return
	}
	ctx.Data["Title"] = "Todos"
	ctx.Data["Todos"] = todos
	ctx.Data["Filter"] = filter
	ctx.Data["MaxTitleLength"] = todo_model.MaxTitleLength
	ctx.HTML(http.StatusOK, tplList)
}

func loadTodo(ctx *context.Context) *todo_model.Todo {
	t, err := todo_model.Get(ctx.Req.Context(), ctx.PathParamInt64("id"))
	if err != nil {
		ctx.NotFoundOrServerError("Get", err)
		return nil
	}
	return t
}

// View renders one item (used by "cancel" in the edit form): GET /todos/{id}
func View(ctx *context.Context) {
	t := loadTodo(ctx)
	if t == nil {
		return
	}
	ctx.Data["Todo"] = t
	ctx.Data["Filter"] = filterFromRequest(ctx)
	ctx.HTML(http.StatusOK, tplItem)
}

// Edit renders the inline edit form: GET /todos/{id}/edit
func Edit(ctx *context.Context) {
	t := loadTodo(ctx)
	if t == nil {
		return
	}
	ctx.Data["Todo"] = t
	ctx.Data["Filter"] = filterFromRequest(ctx)
	ctx.Data["MaxTitleLength"] = todo_model.MaxTitleLength
	ctx.HTML(http.StatusOK, tplEdit)
}

// Create adds a todo: POST /todos
func Create(ctx *context.Context) {
	t, err := todo_model.Create(ctx.Req.Context(), ctx.FormString("title"))
	if err != nil {
		ctx.NotFoundOrServerError("Create", err)
		return
	}
	if !ctx.IsHTMX() {
		ctx.Redirect("/")
		return
	}
	if !prepareCounts(ctx) {
		return
	}
	filter := todo_model.ParseFilter(ctx.FormString("filter"))
	if filter == todo_model.FilterDone {
		t = nil // a new todo is never done: keep it out of the "done" list
	}
	ctx.Data["Todo"] = t
	ctx.Data["Filter"] = filter
	ctx.HTML(http.StatusOK, tplCreated)
}

// Update renames a todo: POST /todos/{id}/edit
func Update(ctx *context.Context) {
	t := loadTodo(ctx)
	if t == nil {
		return
	}
	if err := todo_model.Rename(ctx.Req.Context(), t, ctx.FormString("title")); err != nil {
		ctx.NotFoundOrServerError("Rename", err)
		return
	}
	respondChanged(ctx, t)
}

// Toggle flips the done flag: POST /todos/{id}/toggle
func Toggle(ctx *context.Context) {
	t := loadTodo(ctx)
	if t == nil {
		return
	}
	if err := todo_model.SetDone(ctx.Req.Context(), t, !t.Done); err != nil {
		ctx.ServerError("SetDone", err)
		return
	}
	respondChanged(ctx, t)
}

// Delete removes a todo: POST /todos/{id}/delete
func Delete(ctx *context.Context) {
	if err := todo_model.Delete(ctx.Req.Context(), ctx.PathParamInt64("id")); err != nil {
		ctx.NotFoundOrServerError("Delete", err)
		return
	}
	respondChanged(ctx, nil)
}

// ClearDone removes all completed todos: POST /todos/clear-done
func ClearDone(ctx *context.Context) {
	if _, err := todo_model.DeleteDone(ctx.Req.Context()); err != nil {
		ctx.ServerError("DeleteDone", err)
		return
	}
	// the set of visible rows changes arbitrarily: reload the list
	ctx.Redirect(listURL(todo_model.ParseFilter(ctx.FormString("filter"))))
}

// respondChanged renders the item and the counters. The item is omitted (so
// htmx removes the row) when it was deleted or no longer matches the filter.
func respondChanged(ctx *context.Context, t *todo_model.Todo) {
	filter := todo_model.ParseFilter(ctx.FormString("filter"))
	if !ctx.IsHTMX() {
		ctx.Redirect(listURL(filter))
		return
	}
	if !prepareCounts(ctx) {
		return
	}
	if t != nil && (filter == todo_model.FilterActive && t.Done || filter == todo_model.FilterDone && !t.Done) {
		t = nil
	}
	ctx.Data["Todo"] = t
	ctx.Data["Filter"] = filter
	ctx.HTML(http.StatusOK, tplChanged)
}
