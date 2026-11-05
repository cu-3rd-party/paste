package todo_test

import (
	"strings"
	"testing"

	"github.com/pxc1984/template-go-htmx/models/db"
	todo_model "github.com/pxc1984/template-go-htmx/models/todo"
	"github.com/pxc1984/template-go-htmx/models/unittest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalizeTitle(t *testing.T) {
	title, err := todo_model.NormalizeTitle("  hi  ")
	require.NoError(t, err)
	assert.Equal(t, "hi", title)

	_, err = todo_model.NormalizeTitle(" ")
	require.ErrorIs(t, err, db.ErrInvalidArgument)

	_, err = todo_model.NormalizeTitle(strings.Repeat("я", todo_model.MaxTitleLength+1))
	require.ErrorIs(t, err, db.ErrInvalidArgument)
}

func TestList(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	for filter, ids := range map[todo_model.Filter][]int64{
		todo_model.FilterAll:    {1, 2, 3},
		todo_model.FilterActive: {1, 3},
		todo_model.FilterDone:   {2},
	} {
		todos, err := todo_model.List(t.Context(), filter)
		require.NoError(t, err)
		got := make([]int64, 0, len(todos))
		for _, todo := range todos {
			got = append(got, todo.ID)
		}
		assert.Equal(t, ids, got, "filter %s", filter)
	}
}

func TestCreateAndDelete(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	created, err := todo_model.Create(t.Context(), "new")
	require.NoError(t, err)
	assert.Positive(t, created.CreatedUnix)
	unittest.AssertExistsAndLoadBean(t, &todo_model.Todo{ID: created.ID, Title: "new"})

	require.NoError(t, todo_model.Delete(t.Context(), created.ID))
	unittest.AssertNotExistsBean(t, &todo_model.Todo{ID: created.ID})
	require.ErrorIs(t, todo_model.Delete(t.Context(), created.ID), db.ErrNotExist)
}

func TestSetDoneAndCount(t *testing.T) {
	unittest.PrepareTestDatabase(t)

	todo, err := todo_model.Get(t.Context(), 1)
	require.NoError(t, err)
	require.NoError(t, todo_model.SetDone(t.Context(), todo, true))

	counts, err := todo_model.Count(t.Context())
	require.NoError(t, err)
	assert.Equal(t, todo_model.Counts{Total: 3, Active: 1, Done: 2}, counts)

	n, err := todo_model.DeleteDone(t.Context())
	require.NoError(t, err)
	assert.EqualValues(t, 2, n)
}

func TestGetNotExist(t *testing.T) {
	unittest.PrepareTestDatabase(t)
	_, err := todo_model.Get(t.Context(), 999)
	require.ErrorIs(t, err, db.ErrNotExist)
	assert.ErrorAs(t, err, &todo_model.ErrTodoNotExist{})
}
