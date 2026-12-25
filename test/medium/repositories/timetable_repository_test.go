package repositories

import (
	"context"
	"time"

	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/skudra-go/ant"

	requester "github.com/MaroonRides/api/apps/requester/repositories"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

var _ = Describe("TimetableRepository", Label("medium", "repository"), func() {
	It("replaces the timetable of a service date that starts at local midnight", func() {
		ctx := context.Background()
		database := test.Configure()
		repo := requester.NewTimetableRepository(database)
		stored := test.CreateNetwork(database, "a").Timetable
		serviceDate := time.Date(2026, 9, 27, 0, 0, 0, 0, time.FixedZone("CDT", -5*60*60))
		departures := []time.Time{serviceDate.Add(8 * time.Hour)}

		Expect(repo.SyncTimetables(ctx, serviceDate, []uuid.UUID{stored.StopID}, []model.Timetable{
			{StopID: stored.StopID, ServiceDate: serviceDate, Departures: departures},
		})).To(Succeed())

		timetable, err := database.Timetables.Single(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(timetable.ID).To(Equal(stored.ID))
		Expect(timetable.Departures).To(HaveExactElements(BeTemporally("==", departures[0])))
	})

	It("deletes past timetables without tombstones, and still records other deletes", func() {
		ctx := context.Background()
		database := test.Configure()
		repo := requester.NewTimetableRepository(database)
		past, removed := test.CreateNetwork(database, "a").Timetable, test.CreateNetwork(database, "b").Timetable
		test.Exec(database, `UPDATE "timetable" SET "serviceDate" = "serviceDate" + 1 WHERE "id" = ?`, removed.ID)

		Expect(repo.DeleteTimetablesBefore(ctx, past.ServiceDate.AddDate(0, 0, 1))).To(Succeed())
		test.Exec(database, `DELETE FROM "timetable" WHERE "id" = ?`, removed.ID)

		Expect(database.Timetables.Count(ctx)).To(BeZero())
		Expect(ant.Pluck(ctx, database.TimetableAudits.Query(), &model.TimetableAudits.TimetableID)).To(Equal([]uuid.UUID{removed.ID}))
	})
})
