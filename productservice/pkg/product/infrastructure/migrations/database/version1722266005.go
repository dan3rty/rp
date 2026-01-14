package database

import (
	"context"

	"gitea.xscloud.ru/xscloud/golib/pkg/infrastructure/migrator"
	"gitea.xscloud.ru/xscloud/golib/pkg/infrastructure/mysql"
	"github.com/pkg/errors"
)

func NewVersion1722266005(client mysql.ClientContext) migrator.Migration {
	return &version1722266005{
		client: client,
	}
}

type version1722266005 struct {
	client mysql.ClientContext
}

func (v version1722266005) Version() int64 {
	return 1722266005
}

func (v version1722266005) Description() string {
	return "Add quantity to product table"
}

func (v version1722266005) Up(ctx context.Context) error {
	_, err := v.client.ExecContext(ctx, `
		ALTER TABLE product
		ADD COLUMN quantity INT NOT NULL DEFAULT 0;
	`)
	return errors.WithStack(err)
}
