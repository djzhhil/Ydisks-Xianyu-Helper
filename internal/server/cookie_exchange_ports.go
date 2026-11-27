package server

import (
	"context"
	accountapp "xianyu-go/internal/application/account"
)

// CookieExchangePort 只提供授权快照与增量提交，禁止扩大通用账号 DTO。
type CookieExchangePort interface {
	// Snapshot 按上下文、用户与账号返回专用授权快照。
	Snapshot(context.Context, int64, string) (accountapp.ExchangeSnapshot, error)
	// Commit 按上下文、用户、账号、旧版本和有序响应返回非敏感结果。
	Commit(context.Context, int64, string, string, []accountapp.ExchangeBatch) (accountapp.ExchangeCommit, error)
}
