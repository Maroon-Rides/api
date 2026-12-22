package repositories

import (
	"context"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	requester "github.com/MaroonRides/api/apps/requester/repositories"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("TimetableRepository", Label("medium", "repository"), func() {
	It("deletes past timetables without tombstones, and still records other deletes", func() {
		ctx := context.Background()
		bundb := test.Configure()
		repo := requester.NewTimetableRepository(bundb)
		past, removed := test.CreateNetwork(bundb, "a").Timetable, test.CreateNetwork(bundb, "b").Timetable
		test.Exec(bundb, `UPDATE "timetable" SET "serviceDate" = "serviceDate" + 1 WHERE "id" = ?`, removed.ID)

		Expect(repo.DeleteTimetablesBefore(ctx, past.ServiceDate.AddDate(0, 0, 1))).To(Succeed())
		test.Exec(bundb, `DELETE FROM "timetable" WHERE "id" = ?`, removed.ID)

		Expect(bundb.NewSelect().Model((*model.Timetable)(nil)).Count(ctx)).To(BeZero())
		var tombstones []uuid.UUID
		Expect(bundb.NewSelect().Model((*model.TimetableAudit)(nil)).Column("timetableId").Scan(ctx, &tombstones)).To(Succeed())
		Expect(tombstones).To(Equal([]uuid.UUID{removed.ID}))
	})
})
