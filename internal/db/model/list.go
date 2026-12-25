package model

import (
	"database/sql/driver"

	"github.com/skudra-go/ant"
)

// List is a jsonb column with a list. A nil list is stored as an empty one.
type List[T any] []T

func (l List[T]) Value() (driver.Value, error) {
	return ant.JSON[[]T]{V: append([]T{}, l...)}.Value()
}

func (l *List[T]) Scan(src any) error {
	var column ant.JSON[[]T]
	err := column.Scan(src)
	*l = column.V
	return err
}

func (List[T]) ColumnType(string) string { return "jsonb" }
