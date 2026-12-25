package migrations

import (
	"context"
	"io/fs"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/internal/db"
	"github.com/MaroonRides/api/internal/db/migrations"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("a database from release 1.9.4", Label("medium", "migrations"), func() {
	It("keeps its rows and gets the later migrations", func() {
		ctx := context.Background()
		dsn := test.CreateDatabase()
		database, err := db.Open(dsn)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(database.Close)

		schema, err := fs.ReadFile(migrations.FS, "versions/0001_baseline.up.sql")
		Expect(err).NotTo(HaveOccurred())
		test.Exec(database, `DROP SCHEMA public CASCADE; CREATE SCHEMA public`)
		test.Exec(database, string(schema))
		network := test.CreateNetwork(database, "a")

		Expect(db.Migrate(ctx, database, dsn)).To(Succeed())
		Expect(db.Migrate(ctx, database, dsn)).To(Succeed(), "a second start")

		timetable, err := database.Timetables.Single(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(*timetable).To(Equal(network.Timetable))
		Expect(database.TimetableAudits.Count(ctx)).To(BeZero())
	})
})
