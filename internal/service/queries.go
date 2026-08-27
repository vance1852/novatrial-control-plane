package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vance1852/novatrial-control-plane/internal/apperr"
)

type TrialListOptions struct {
	Status, Search string
	Limit, Offset  int
	Descending     bool
}
type TrialPage struct {
	Items                []Trial
	Total, Limit, Offset int
}

func (service *Service) GetTrial(ctx context.Context, id string) (Trial, error) {
	if err := requireQueryContext(ctx); err != nil {
		return Trial{}, err
	}
	ctx = queryContext(ctx)
	var item Trial
	var created, updated string
	err := service.database.SQL().QueryRowContext(ctx, "SELECT id,code,title,status,enrollment_limit,enrolled_count,version,created_at,updated_at FROM trials WHERE id=?", id).Scan(&item.ID, &item.Code, &item.Title, &item.Status, &item.EnrollmentLimit, &item.EnrolledCount, &item.Version, &created, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return Trial{}, apperr.New(apperr.CodeNotFound, "trial was not found")
	}
	if err != nil {
		return Trial{}, err
	}
	item.CreatedAt, _ = parseTime(created)
	item.UpdatedAt, _ = parseTime(updated)
	return item, nil
}

func (service *Service) ListTrials(ctx context.Context, options TrialListOptions) (TrialPage, error) {
	if err := requireQueryContext(ctx); err != nil {
		return TrialPage{}, err
	}
	ctx = queryContext(ctx)
	if options.Limit == 0 {
		options.Limit = 50
	}
	if options.Limit < 1 || options.Limit > 200 || options.Offset < 0 {
		return TrialPage{}, apperr.New(apperr.CodeInvalid, "pagination is invalid")
	}
	clauses := []string{"1=1"}
	args := []any{}
	if options.Status != "" {
		clauses = append(clauses, "status=?")
		args = append(args, options.Status)
	}
	if options.Search != "" {
		clauses = append(clauses, "(LOWER(code) LIKE ? OR LOWER(title) LIKE ?)")
		pattern := "%" + strings.ToLower(options.Search) + "%"
		args = append(args, pattern, pattern)
	}
	where := strings.Join(clauses, " AND ")
	var total int
	if err := service.database.SQL().QueryRowContext(ctx, "SELECT COUNT(*) FROM trials WHERE "+where, args...).Scan(&total); err != nil {
		return TrialPage{}, err
	}
	direction := "ASC"
	if options.Descending {
		direction = "DESC"
	}
	query := fmt.Sprintf("SELECT id,code,title,status,enrollment_limit,enrolled_count,version,created_at,updated_at FROM trials WHERE %s ORDER BY updated_at %s,id %s LIMIT ? OFFSET ?", where, direction, direction)
	rows, err := service.database.SQL().QueryContext(ctx, query, append(args, options.Limit, options.Offset)...)
	if err != nil {
		return TrialPage{}, err
	}
	defer rows.Close()
	items := []Trial{}
	for rows.Next() {
		var item Trial
		var created, updated string
		if err := rows.Scan(&item.ID, &item.Code, &item.Title, &item.Status, &item.EnrollmentLimit, &item.EnrolledCount, &item.Version, &created, &updated); err != nil {
			return TrialPage{}, err
		}
		item.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		item.UpdatedAt, _ = time.Parse(time.RFC3339Nano, updated)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return TrialPage{}, err
	}
	return TrialPage{Items: items, Total: total, Limit: options.Limit, Offset: options.Offset}, nil
}
