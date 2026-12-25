// Command schema writes and checks the migrations: go run ./internal/db/schema diff <name>
package main

import (
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/skudra-go/ant"
	"github.com/skudra-go/ant/dialect/postgres"
	"github.com/skudra-go/ant/migrate"

	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/internal/db/sync"
)

func main() {
	migrate.Main[model.DB](postgres.Dialect, migrate.Config{
		Dir:     "internal/db/migrations",
		Options: []ant.Option{sync.Varchar},
		Ignore:  []string{"goose_db_version"},
	})
}
