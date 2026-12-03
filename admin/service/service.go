package service

import "errors"

const PageSize = 50

var ErrNotFound = errors.New("not found")

func offset(page int) int {
	if page < 1 {
		page = 1
	}
	return (page - 1) * PageSize
}

// trimPage drops the extra row fetched to detect whether a next page exists.
func trimPage[T any](rows []T) ([]T, bool) {
	if len(rows) > PageSize {
		return rows[:PageSize], true
	}
	return rows, false
}
