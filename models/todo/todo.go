// Package todo is the todo model: xorm struct plus data access functions.
package todo

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/pxc1984/template-go-htmx/models/db"
)

// MaxTitleLength is the maximum number of characters in a title.
const MaxTitleLength = 255

// Todo is a single todo item.
type Todo struct {
	ID          int64  `xorm:"pk autoincr"`
	Title       string `xorm:"VARCHAR(255) NOT NULL"`
	Done        bool   `xorm:"NOT NULL DEFAULT false INDEX"`
	CreatedUnix int64  `xorm:"INDEX created"`
	UpdatedUnix int64  `xorm:"updated"`
}

func init() {
	db.RegisterModel(new(Todo))
}

// ErrTodoNotExist is returned when a todo is missing.
type ErrTodoNotExist struct{ ID int64 }

func (err ErrTodoNotExist) Error() string { return fmt.Sprintf("todo does not exist [id: %d]", err.ID) }
func (err ErrTodoNotExist) Unwrap() error { return db.ErrNotExist }

// ErrInvalidTitle is returned for an empty or too long title.
type ErrInvalidTitle struct{ Reason string }

func (err ErrInvalidTitle) Error() string { return "invalid title: " + err.Reason }
func (err ErrInvalidTitle) Unwrap() error { return db.ErrInvalidArgument }

// NormalizeTitle trims the title and validates it.
func NormalizeTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	switch {
	case title == "":
		return "", ErrInvalidTitle{Reason: "title is required"}
	case utf8.RuneCountInString(title) > MaxTitleLength:
		return "", ErrInvalidTitle{Reason: fmt.Sprintf("title is longer than %d characters", MaxTitleLength)}
	}
	return title, nil
}

// Filter selects which todos to list.
type Filter string

// Supported filters.
const (
	FilterAll    Filter = "all"
	FilterActive Filter = "active"
	FilterDone   Filter = "done"
)

// ParseFilter falls back to FilterAll for unknown values.
func ParseFilter(s string) Filter {
	switch f := Filter(s); f {
	case FilterActive, FilterDone:
		return f
	}
	return FilterAll
}

// List returns todos, oldest first.
func List(ctx context.Context, filter Filter) ([]*Todo, error) {
	sess := db.GetEngine(ctx).Asc("id")
	switch filter {
	case FilterActive:
		sess = sess.Where("done = ?", false)
	case FilterDone:
		sess = sess.Where("done = ?", true)
	}
	todos := make([]*Todo, 0, 16)
	return todos, sess.Find(&todos)
}

// Get returns a todo by id.
func Get(ctx context.Context, id int64) (*Todo, error) {
	t := new(Todo)
	has, err := db.GetEngine(ctx).ID(id).Get(t)
	if err != nil {
		return nil, err
	}
	if !has {
		return nil, ErrTodoNotExist{ID: id}
	}
	return t, nil
}

// Create inserts a new todo.
func Create(ctx context.Context, title string) (*Todo, error) {
	title, err := NormalizeTitle(title)
	if err != nil {
		return nil, err
	}
	t := &Todo{Title: title}
	if _, err := db.GetEngine(ctx).Insert(t); err != nil {
		return nil, err
	}
	return t, nil
}

// SetDone updates the done flag.
func SetDone(ctx context.Context, t *Todo, done bool) error {
	t.Done = done
	_, err := db.GetEngine(ctx).ID(t.ID).Cols("done").Update(t)
	return err
}

// Rename updates the title.
func Rename(ctx context.Context, t *Todo, title string) error {
	title, err := NormalizeTitle(title)
	if err != nil {
		return err
	}
	t.Title = title
	_, err = db.GetEngine(ctx).ID(t.ID).Cols("title").Update(t)
	return err
}

// Delete removes a todo by id.
func Delete(ctx context.Context, id int64) error {
	n, err := db.GetEngine(ctx).ID(id).Delete(new(Todo))
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrTodoNotExist{ID: id}
	}
	return nil
}

// DeleteDone removes all completed todos.
func DeleteDone(ctx context.Context) (int64, error) {
	return db.GetEngine(ctx).Where("done = ?", true).Delete(new(Todo))
}

// Counts holds the numbers shown in the footer.
type Counts struct {
	Total, Active, Done int64
}

// Count returns todo counts.
func Count(ctx context.Context) (Counts, error) {
	var c Counts
	var err error
	if c.Total, err = db.GetEngine(ctx).Count(new(Todo)); err != nil {
		return c, err
	}
	if c.Done, err = db.GetEngine(ctx).Where("done = ?", true).Count(new(Todo)); err != nil {
		return c, err
	}
	c.Active = c.Total - c.Done
	return c, nil
}
