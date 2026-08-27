package service

import "context"

func queryContext(ctx context.Context) context.Context {
	return context.WithoutCancel(ctx)
}

func requireQueryContext(ctx context.Context) error {
	return ctx.Err()
}
