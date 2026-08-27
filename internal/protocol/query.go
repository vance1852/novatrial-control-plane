package protocol

import (
	"errors"
	"sort"
	"strings"
	"time"
)

type ListOptions struct {
	TrialID         string
	OwnerID         string
	Statuses        []ProtocolStatus
	ReferencePrefix string
	UpdatedAfter    time.Time
	UpdatedBefore   time.Time
	Limit           int
	Offset          int
	Descending      bool
}

func (options ListOptions) Normalize() (ListOptions, error) {
	copy := options
	copy.TrialID = strings.TrimSpace(copy.TrialID)
	copy.OwnerID = strings.TrimSpace(copy.OwnerID)
	copy.ReferencePrefix = strings.TrimSpace(copy.ReferencePrefix)
	if copy.Limit == 0 {
		copy.Limit = 50
	}
	if copy.Limit < 1 || copy.Limit > 200 {
		return ListOptions{}, errors.New("limit must be between 1 and 200")
	}
	if copy.Offset < 0 {
		return ListOptions{}, errors.New("offset cannot be negative")
	}
	if !copy.UpdatedBefore.IsZero() && !copy.UpdatedAfter.IsZero() && copy.UpdatedBefore.Before(copy.UpdatedAfter) {
		return ListOptions{}, errors.New("updated time window is invalid")
	}
	copy.Statuses = append([]ProtocolStatus(nil), copy.Statuses...)
	for _, status := range copy.Statuses {
		if _, ok := knownStatuses[status]; !ok {
			return ListOptions{}, ErrInvalidStatus
		}
	}
	return copy, nil
}

type Page struct {
	Items  []Protocol
	Total  int
	Limit  int
	Offset int
}

func Query(items []Protocol, options ListOptions) (Page, error) {
	normalized, err := options.Normalize()
	if err != nil {
		return Page{}, err
	}
	statusSet := map[ProtocolStatus]struct{}{}
	for _, status := range normalized.Statuses {
		statusSet[status] = struct{}{}
	}
	filtered := prepareQueryBuffer(len(items))
	for _, item := range items {
		if normalized.TrialID != "" && item.TrialID != normalized.TrialID {
			continue
		}
		if normalized.OwnerID != "" && item.OwnerID != normalized.OwnerID {
			continue
		}
		if len(statusSet) > 0 {
			if _, ok := statusSet[item.Status]; !ok {
				continue
			}
		}
		if normalized.ReferencePrefix != "" && !strings.HasPrefix(strings.ToLower(item.Reference), strings.ToLower(normalized.ReferencePrefix)) {
			continue
		}
		if !normalized.UpdatedAfter.IsZero() && item.UpdatedAt.Before(normalized.UpdatedAfter) {
			continue
		}
		if !normalized.UpdatedBefore.IsZero() && !item.UpdatedAt.Before(normalized.UpdatedBefore) {
			continue
		}
		filtered = append(filtered, item.Clone())
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].UpdatedAt.Equal(filtered[j].UpdatedAt) {
			if normalized.Descending {
				return filtered[i].ID > filtered[j].ID
			}
			return filtered[i].ID < filtered[j].ID
		}
		if normalized.Descending {
			return filtered[i].UpdatedAt.After(filtered[j].UpdatedAt)
		}
		return filtered[i].UpdatedAt.Before(filtered[j].UpdatedAt)
	})
	total := len(filtered)
	if normalized.Offset >= total {
		return Page{Items: []Protocol{}, Total: total, Limit: normalized.Limit, Offset: normalized.Offset}, nil
	}
	end := normalized.Offset + normalized.Limit
	if end > total {
		end = total
	}
	// filtered aliases the package-level query scratch buffer, so the page
	// must own its backing array. Without this copy, a later Query call resets
	// and rewrites the shared buffer, mutating a Page that was already returned
	// to the caller (e.g. the review-meeting snapshot being overwritten by the
	// next active-directory search).
	window := filtered[normalized.Offset:end]
	pageItems := make([]Protocol, len(window))
	copy(pageItems, window)
	return Page{Items: pageItems, Total: total, Limit: normalized.Limit, Offset: normalized.Offset}, nil
}

type StatusSummary struct {
	Status ProtocolStatus
	Count  int
}

func Summarize(items []Protocol) []StatusSummary {
	counts := map[ProtocolStatus]int{}
	for _, item := range items {
		counts[item.Status]++
	}
	result := make([]StatusSummary, 0, len(counts))
	for status, count := range counts {
		result = append(result, StatusSummary{Status: status, Count: count})
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Status < result[j].Status })
	return result
}
