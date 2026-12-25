package enum

import "reflect"

// Reflects a namespace struct so each enum lists its values exactly once and gusset needs no second hand-maintained list.
func Values[T any](namespace any) []T {
	v := reflect.ValueOf(namespace)
	out := make([]T, 0, v.NumField())
	for _, field := range v.Fields() {
		out = append(out, field.Interface().(T))
	}
	return out
}
