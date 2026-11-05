package migrations

import "xorm.io/xorm"

func v1CreateTodo(x *xorm.Engine) error {
	type Todo struct {
		ID          int64  `xorm:"pk autoincr"`
		Title       string `xorm:"VARCHAR(255) NOT NULL"`
		Done        bool   `xorm:"NOT NULL DEFAULT false INDEX"`
		CreatedUnix int64  `xorm:"INDEX created"`
		UpdatedUnix int64  `xorm:"updated"`
	}
	return x.Sync(new(Todo))
}
