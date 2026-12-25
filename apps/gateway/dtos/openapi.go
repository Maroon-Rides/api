package dtos

import (
	"maps"
	"reflect"
	"slices"

	"github.com/danielgtaylor/huma/v2"
)

const (
	schemaRefPrefix = "#/components/schemas/"

	unionTypeField       = "type"
	syncStreamLineSchema = "SyncStreamLine"
	syncProtocolSchema   = "SyncProtocolVersion"
	syncLineSuffix       = "Line"
	reportEventSuffix    = "Event"

	// Huma leaves out a schema that nothing refers to, and these two only have a reference in an extension.
	streamLineExtension = "x-stream-line"
	typeEnumExtension   = "x-type-enum"
)

// Schema documents ReportEvent as a union of every event type, for generated clients.
func (ReportEvent) Schema(r huma.Registry) *huma.Schema {
	return union(r, ReportPayloads, func(eventType ReportEventType, payload *huma.Schema) *huma.Schema {
		return variant(r, string(eventType)+reportEventSuffix, string(eventType), map[string]*huma.Schema{"payload": payload})
	})
}

// Schema also documents the lines a protocol sends, since gusset describes a file only as bytes.
func (SyncProtocolVersion) Schema(r huma.Registry) *huma.Schema {
	r.Map()[syncStreamLineSchema] = union(r, SyncPayloads, func(entity SyncEntityType, payload *huma.Schema) *huma.Schema {
		return variant(r, string(entity)+syncLineSuffix, string(entity), map[string]*huma.Schema{
			"ack":  {Type: huma.TypeString},
			"data": payload,
		})
	})
	r.Map()[syncProtocolSchema] = &huma.Schema{Type: huma.TypeInteger, Extensions: map[string]any{
		"enum":              SyncProtocolVersion(0).Values(),
		streamLineExtension: &huma.Schema{Ref: schemaRefPrefix + syncStreamLineSchema},
	}}
	return &huma.Schema{Ref: schemaRefPrefix + syncProtocolSchema}
}

// union keeps its variants in Extensions, which Huma publishes but does not validate. The services decide what to do
// with a value that no variant describes.
func union[T ~string](r huma.Registry, payloads map[T]any, variantOf func(T, *huma.Schema) *huma.Schema) *huma.Schema {
	variants, mapping := []*huma.Schema{}, map[string]string{}
	for _, value := range slices.Sorted(maps.Keys(payloads)) {
		ref := variantOf(value, r.Schema(reflect.TypeOf(payloads[value]), true, ""))
		variants = append(variants, ref)
		mapping[string(value)] = ref.Ref
	}
	return &huma.Schema{Extensions: map[string]any{
		typeEnumExtension: r.Schema(reflect.TypeFor[T](), true, ""),
		"oneOf":           variants,
		"discriminator":   &huma.Discriminator{PropertyName: unionTypeField, Mapping: mapping},
	}}
}

func variant(r huma.Registry, name, value string, fields map[string]*huma.Schema) *huma.Schema {
	fields[unionTypeField] = &huma.Schema{Type: huma.TypeString, Const: value}
	r.Map()[name] = &huma.Schema{Type: huma.TypeObject, Properties: fields, Required: slices.Sorted(maps.Keys(fields))}
	return &huma.Schema{Ref: schemaRefPrefix + name}
}

// The control lines have no payload yet, and their schemas promise nothing about it.
func (SyncResetV1) Schema(huma.Registry) *huma.Schema { return &huma.Schema{} }

func (SyncCompleteV1) Schema(huma.Registry) *huma.Schema { return &huma.Schema{} }
