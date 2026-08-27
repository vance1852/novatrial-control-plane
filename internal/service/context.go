package service

import "context"

// queryContext derives the context used for read-only trial queries. It must
// preserve cancellation from the caller so that an abandoned request (for
// example a coordinator closing the trial details page) is observed before the
// query reaches the database, rather than letting the read continue to hold a
// connection after the request context has been cancelled.
func queryContext(ctx context.Context) context.Context {
	return ctx
}

// requireQueryContext fails fast when the request context is already cancelled,
// so a cancelled request returns before entering the database instead of
// acquiring a connection that the caller will never read.
func requireQueryContext(ctx context.Context) error {
	return ctx.Err()
}
