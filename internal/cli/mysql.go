package cli

import (
	"context"

	"gorm.io/gorm"
)

const (
	SessionKey = "__session__"
)

var CfDb *gorm.DB

func Begin(ctx context.Context) (context.Context, *gorm.DB) {
	tx := CfDb.Begin()
	ctx = context.WithValue(ctx, "SessionKey", tx)
	return ctx, tx
}

func Session(ctx context.Context) *gorm.DB {
	if tx, ok := ctx.Value(SessionKey).(*gorm.DB); ok {
		return tx.WithContext(ctx)
	} else {
		return CfDb.WithContext(ctx)
	}
}
