package controllers_test

import (
	"encoding/json"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/apps/gateway/controllers"
	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/services"
)

type schema struct {
	Enum          []any `json:"enum"`
	Discriminator struct {
		Mapping map[string]string `json:"mapping"`
	} `json:"discriminator"`
}

// The app imports these schemas by name.
var _ = Describe("OpenAPI document", Label("unit"), func() {
	var schemas map[string]schema

	BeforeEach(func() {
		app := start(
			metrics.NewSyncMetrics, newSyncServiceWithoutDatabase, controllers.NewSyncController,
			metrics.NewReportMetrics, services.NewReportService, controllers.NewReportController,
		)
		raw, err := app.Command("openapi")
		Expect(err).NotTo(HaveOccurred())

		var doc struct {
			Components struct {
				Schemas map[string]schema `json:"schemas"`
			} `json:"components"`
		}
		Expect(json.Unmarshal([]byte(raw), &doc)).To(Succeed())
		schemas = doc.Components.Schemas
	})

	It("describes a stream line as a union of every entity type", func() {
		Expect(schemas["SyncStreamLine"].Discriminator.Mapping).To(HaveLen(len(dtos.SyncEntityType("").Values())))
	})

	It("describes a report event as a union of every event type", func() {
		Expect(schemas["ReportEvent"].Discriminator.Mapping).To(HaveLen(len(dtos.ReportEventType("").Values())))
	})

	It("publishes the enums", func() {
		Expect(schemas["SyncRequestType"].Enum).To(HaveLen(len(dtos.SyncRequestType("").Values())))
		Expect(schemas["SyncEntityType"].Enum).To(HaveLen(len(dtos.SyncEntityType("").Values())))
		Expect(schemas["SyncProtocolVersion"].Enum).To(HaveLen(len(dtos.SyncProtocolVersion(0).Values())))
	})
})
