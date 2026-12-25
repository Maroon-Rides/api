package controllers_test

import (
	"encoding/json"
	"regexp"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/apps/gateway/controllers"
	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/apps/gateway/metrics"
	"github.com/MaroonRides/api/apps/gateway/services"
)

const componentPrefix = "#/components/schemas/"

var schemaRef = regexp.MustCompile(`"` + componentPrefix + `([^"]+)"`)

type schema struct {
	Ref           string            `json:"$ref"`
	Const         string            `json:"const"`
	Enum          []any             `json:"enum"`
	Required      []string          `json:"required"`
	Properties    map[string]schema `json:"properties"`
	OneOf         []schema          `json:"oneOf"`
	Discriminator struct {
		PropertyName string            `json:"propertyName"`
		Mapping      map[string]string `json:"mapping"`
	} `json:"discriminator"`
}

var _ = Describe("OpenAPI document", Label("unit"), func() {
	var (
		raw     string
		schemas map[string]schema
	)

	BeforeEach(func() {
		app := start(
			metrics.NewSyncMetrics, newSyncServiceWithoutDatabase, controllers.NewSyncController,
			metrics.NewReportMetrics, services.NewReportService, controllers.NewReportController,
		)
		var err error
		raw, err = app.Command("openapi")
		Expect(err).NotTo(HaveOccurred())

		var doc struct {
			Components struct {
				Schemas map[string]schema `json:"schemas"`
			} `json:"components"`
		}
		Expect(json.Unmarshal([]byte(raw), &doc)).To(Succeed())
		schemas = doc.Components.Schemas
	})

	expectUnion := func(name, suffix, payloadField string, variants []string, required ...string) {
		union := schemas[name]
		ExpectWithOffset(1, union.OneOf).To(HaveLen(len(variants)))
		ExpectWithOffset(1, union.Discriminator.PropertyName).To(Equal("type"))
		for _, variant := range variants {
			ExpectWithOffset(1, union.Discriminator.Mapping).To(HaveKeyWithValue(variant, componentPrefix+variant+suffix))
			ExpectWithOffset(1, schemas[variant+suffix].Properties["type"].Const).To(Equal(variant))
			ExpectWithOffset(1, schemas[variant+suffix].Properties[payloadField].Ref).To(HavePrefix(componentPrefix))
			ExpectWithOffset(1, schemas[variant+suffix].Required).To(ConsistOf(required))
		}
	}

	It("describes a stream line as a union of every entity type", func() {
		expectUnion("SyncStreamLine", "Line", "data", texts(dtos.SyncEntityType("").Values()), "type", "ack", "data")
	})

	It("describes a report event as a union of every event type", func() {
		expectUnion("ReportEvent", "Event", "payload", texts(dtos.ReportEventType("").Values()), "type", "payload")
	})

	It("publishes the enums the app imports by name", func() {
		Expect(schemas["SyncRequestType"].Enum).To(HaveLen(len(dtos.SyncRequestType("").Values())))
		Expect(schemas["SyncEntityType"].Enum).To(HaveLen(len(dtos.SyncEntityType("").Values())))
		Expect(schemas["SyncProtocolVersion"].Enum).To(HaveLen(len(dtos.SyncProtocolVersion(0).Values())))
	})

	It("refers only to schemas it contains", func() {
		for _, match := range schemaRef.FindAllStringSubmatch(raw, -1) {
			Expect(schemas).To(HaveKey(strings.TrimPrefix(match[1], componentPrefix)))
		}
	})
})

func texts[T ~string](values []T) []string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = string(value)
	}
	return out
}
