package migrations

import "xorm.io/xorm"

func v1CreatePaste(x *xorm.Engine) error {
	type Paste struct {
		ID          int64  `xorm:"pk autoincr"`
		Slug        string `xorm:"VARCHAR(16) UNIQUE NOT NULL"`
		Name        string `xorm:"VARCHAR(255) NOT NULL DEFAULT ''"`
		ContentType string `xorm:"VARCHAR(255) NOT NULL"`
		Size        int64  `xorm:"NOT NULL"`
		IsText      bool   `xorm:"NOT NULL DEFAULT false"`
		Language    string `xorm:"VARCHAR(64) NOT NULL DEFAULT ''"`
		OwnerHash   string `xorm:"VARCHAR(64) NOT NULL INDEX"`
		CreatedUnix int64  `xorm:"INDEX created"`
		ExpiresUnix int64  `xorm:"NOT NULL INDEX"`
	}
	return x.Sync(new(Paste))
}
