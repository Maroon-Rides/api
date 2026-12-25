package sync

import (
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/samber/lo"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/schema"
)

// A column tagged sync:"nosync" stays off the stream. Every other column on a
// Syncable model rides it, so a missing tag publishes a column rather than
// hiding one.
const (
	Tag    = "sync"
	NoSync = "nosync"
)

// Varchar gives strings the column type that the tables have, where ant defaults to text.
var Varchar = ant.WithConvention(func(m *ant.ModelConvention) {
	for _, field := range m.Fields() {
		if field.Type.Kind() == reflect.String {
			field.SetType("character varying")
		}
	}
})

type Syncable struct {
	UpdatedAt time.Time `ant:"column=updatedAt,default=clock_timestamp()" sync:"nosync"`
	UpdateID  uuid.UUID `ant:"column=updateId,default=uuidv7()" sync:"nosync"`
}

var syncables = ant.Fields[Syncable]()

// Configure runs for every model that embeds Syncable. The bump trigger keeps updatedAt, so ant must not.
func (Syncable) Configure(b *ant.ModelBuilder[Syncable]) {
	b.NoTimestamps()
	b.Index(&syncables.UpdateID)
}

type Tombstone struct {
	ID        uuid.UUID `ant:"default=uuidv7()"`
	DeletedAt time.Time `ant:"column=deletedAt,default=clock_timestamp()"`
}

var tombstones = ant.Fields[Tombstone]()

func (Tombstone) Configure(b *ant.ModelBuilder[Tombstone]) { b.Index(&tombstones.DeletedAt) }

// Row is a synced row or tombstone, positioned in its stream by SyncID.
type Row interface {
	SyncID() uuid.UUID
}

func (s Syncable) SyncID() uuid.UUID  { return s.UpdateID }
func (t Tombstone) SyncID() uuid.UUID { return t.ID }

func (s *Syncable) syncColumn() *uuid.UUID  { return &s.UpdateID }
func (t *Tombstone) syncColumn() *uuid.UUID { return &t.ID }

// Column names the column that SyncID reads.
func Column[M Row]() *uuid.UUID {
	return any(ant.Fields[M]()).(interface{ syncColumn() *uuid.UUID }).syncColumn()
}

type Table struct {
	Name     string
	Key      string
	Audit    string
	AuditKey string
	Synced   []string
	Model    reflect.Type
}

var ident = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// For takes the probes of the models so that Go initializes them before their Configure methods read them.
func For[M, A any](_ *M, _ *A, auditKey string) Table {
	mt, at := describe[M](), describe[A]()

	requireEmbed[M](reflect.TypeFor[Syncable]())
	requireEmbed[A](reflect.TypeFor[Tombstone]())

	if mt.PrimaryKey == nil || len(mt.PrimaryKey.Columns) != 1 {
		panic(fmt.Sprintf("sync: %s needs exactly one primary key column", mt.Name))
	}
	if at.Column(auditKey) == nil {
		panic(fmt.Sprintf("sync: %s has no column %q", at.Name, auditKey))
	}

	t := Table{
		Name:     mt.Name,
		Key:      mt.PrimaryKey.Columns[0],
		Audit:    at.Name,
		AuditKey: auditKey,
		Synced:   syncedColumns(mt, reflect.TypeFor[M]()),
		Model:    reflect.TypeFor[M](),
	}
	if len(t.Synced) == 0 {
		panic(fmt.Sprintf("sync: %s tags every column %q, leaving nothing to sync", mt.Name, NoSync))
	}
	for _, name := range append([]string{t.Name, t.Key, t.Audit, t.AuditKey}, t.Synced...) {
		if !ident.MatchString(name) {
			panic(fmt.Sprintf("sync: %q is not a plain identifier", name))
		}
	}
	return t
}

// TableOf finds the table of M in the struct of tables that db points to.
func TableOf[M any](db ant.Handle) *ant.Table[M] {
	for _, field := range reflect.ValueOf(db).Elem().Fields() {
		if table, ok := field.Addr().Interface().(*ant.Table[M]); ok {
			return table
		}
	}
	panic(fmt.Sprintf("sync: %T has no table of %s", db, reflect.TypeFor[M]()))
}

func syncedColumns(t *schema.Table, model reflect.Type) []string {
	fields := lo.KeyBy(reflect.VisibleFields(model), ColumnName)
	return lo.FilterMap(t.Columns, func(column *schema.Column, _ int) (string, bool) {
		field, ok := fields[column.Name]
		if !ok {
			panic(fmt.Sprintf("sync: %s.%s matches no field of %s", t.Name, column.Name, model.Name()))
		}
		return column.Name, !Ignored(field)
	})
}

// ColumnName is the column of a field, which has a tag if its name is more than one word.
func ColumnName(f reflect.StructField) string {
	for option := range strings.SplitSeq(f.Tag.Get("ant"), ",") {
		if name, ok := strings.CutPrefix(option, "column="); ok {
			return name
		}
	}
	return strings.ToLower(f.Name)
}

func Ignored(f reflect.StructField) bool {
	switch tag := f.Tag.Get(Tag); tag {
	case "":
		return false
	case NoSync:
		return true
	default:
		panic(fmt.Sprintf("sync: %s has tag %s:%q, want %q", f.Name, Tag, tag, NoSync))
	}
}

func describe[M any]() *schema.Table {
	s, err := ant.SchemaOf[struct {
		ant.Context
		Rows ant.Table[M]
	}](postgres.Dialect, Varchar)
	if err != nil {
		panic(fmt.Sprintf("sync: %v", err))
	}
	namespace, name, err := ant.TableOf[M]()
	if err != nil {
		panic(fmt.Sprintf("sync: %v", err))
	}
	return s.Table(schema.Ref{Schema: namespace, Name: name})
}

func requireEmbed[T any](want reflect.Type) {
	typ := reflect.TypeFor[T]()
	for f := range typ.Fields() {
		if f.Anonymous && f.Type == want {
			return
		}
	}
	panic(fmt.Sprintf("sync: %s does not embed sync.%s", typ.Name(), want.Name()))
}
