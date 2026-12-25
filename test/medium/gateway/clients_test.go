package gateway

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/skudra-go/ant"

	"github.com/MaroonRides/api/apps/gateway/dtos"
	"github.com/MaroonRides/api/internal/db/model"
	"github.com/MaroonRides/api/test"
)

func dial(app *gussettest.App, header http.Header) *websocket.Conn {
	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(app.URL(), "http")+"/api/ws", header)
	ExpectWithOffset(1, err).NotTo(HaveOccurred())
	DeferCleanup(conn.Close)
	Expect(conn.SetReadDeadline(time.Now().Add(5 * time.Second))).To(Succeed())
	return conn
}

// The released apps were built against the API from before gusset, so these specs pin what they send and read.
var _ = Describe("released apps", Label("medium", "controller"), func() {
	var app *gussettest.App

	BeforeEach(func() {
		app = startGateway()
	})

	DescribeTable("can call the API and open a websocket from their origin",
		func(origin string) {
			preflight := httptest.NewRequest(http.MethodOptions, "/api/reports", nil)
			preflight.Header.Set("Origin", origin)
			preflight.Header.Set("Access-Control-Request-Method", http.MethodPost)
			preflight.Header.Set("Access-Control-Request-Headers", "content-type,x-app-platform,x-app-version")
			allowed := app.Visitor().Send(preflight)
			Expect(allowed.Header().Get("Access-Control-Allow-Origin")).To(Equal("*"))
			Expect(allowed.Header().Get("Access-Control-Allow-Headers")).To(Equal("content-type,x-app-platform,x-app-version"))

			post := httptest.NewRequest(http.MethodPost, "/api/reports", strings.NewReader(`{"events":[]}`))
			post.Header.Set("Origin", origin)
			post.Header.Set("Sec-Fetch-Site", "cross-site")
			post.Header.Set("Content-Type", "application/json")
			res := app.Visitor().Send(post)
			Expect(res.Code).To(Equal(http.StatusNoContent), res.Body.String())
			Expect(res.Header().Get("Access-Control-Allow-Origin")).To(Equal("*"))

			dial(app, http.Header{"Origin": {origin}})
		},
		Entry("iOS app", "capacitor://localhost"),
		Entry("Android app", "https://localhost"),
		Entry("web app", "https://web.maroonrides.app"),
		Entry("Vite dev server", "http://100.89.139.58:5173"),
	)

	It("get live data for the route they subscribe to", func() {
		database := app.Get[*model.DB]()
		network := test.CreateNetwork(database, "01")
		conn := dial(app, nil)

		Expect(conn.WriteJSON(dtos.WebsocketClientMessage{Type: dtos.WebsocketMessageTypes.Subscribe, RouteID: network.Route.ID})).To(Succeed())
		Expect(conn.WriteJSON(dtos.WebsocketClientMessage{Type: dtos.WebsocketMessageTypes.Ping})).To(Succeed())
		var pong dtos.WebsocketPongMessage
		Expect(conn.ReadJSON(&pong)).To(Succeed())
		Expect(pong.Type).To(Equal(dtos.WebsocketMessageTypes.Pong))

		count, err := database.LiveDataSubscriptions.Where(ant.Eq(&model.LiveDataSubscriptions.RouteID, network.Route.ID)).Count(GinkgoT().Context())
		Expect(err).NotTo(HaveOccurred())
		Expect(count).To(BeEquivalentTo(1))

		// The listener starts beside the server, so the first change can come before it.
		received := make(chan uuid.UUID)
		go func() {
			var message dtos.WebsocketDeparturesMessage
			if conn.ReadJSON(&message) == nil {
				received <- message.RouteID
			}
		}()
		Eventually(func(g Gomega) {
			test.Exec(database, `UPDATE "route" SET "departuresSyncedAt" = COALESCE("departuresSyncedAt", NOW()) + INTERVAL '1 hour' WHERE "id" = ?`, network.Route.ID)
			g.Expect(received).To(Receive(Equal(network.Route.ID)))
		}, "5s", "200ms").Should(Succeed())
	})

	DescribeTable("can open a Socket.IO connection from their origin",
		func(origin string) {
			live := app.Visitor().With("Origin", origin).With("Sec-Fetch-Site", "cross-site").Live("/live")
			Expect(live.Closed()).To(BeFalse())
		},
		Entry("iOS app", "capacitor://localhost"),
		Entry("Android app", "https://localhost"),
		Entry("web app", "https://web.maroonrides.app"),
	)

	It("get live data for the route they select", func() {
		database := app.Get[*model.DB]()
		network := test.CreateNetwork(database, "01")
		live := app.Visitor().Live("/live")

		live.Fails("not_found", "selectRoute", dtos.SelectRoute{RouteID: new(uuid.New())})
		live.Emit[gusset.None]("selectRoute", dtos.SelectRoute{RouteID: &network.Route.ID})
		Expect(live.Events[dtos.RouteDeparturesV1]("RouteDeparturesV1")).To(BeEmpty())
		Expect(ant.Pluck(GinkgoT().Context(), database.LiveDataSubscriptions.Query(), &model.LiveDataSubscriptions.RouteID)).To(Equal([]uuid.UUID{network.Route.ID}))

		// The listener starts beside the server, so the first change can come before it.
		Eventually(func(g Gomega) {
			test.Exec(database, `UPDATE "route" SET "departuresSyncedAt" = COALESCE("departuresSyncedAt", NOW()) + INTERVAL '1 hour' WHERE "id" = ?`, network.Route.ID)
			g.Expect(live.Events[dtos.RouteDeparturesV1]("RouteDeparturesV1")).NotTo(BeEmpty())
		}, "5s", "200ms").Should(Succeed())
	})

	It("still answer the probes of the current deployment", func() {
		Expect(app.Visitor().Send(httptest.NewRequest(http.MethodGet, "/healthz", nil)).Code).To(Equal(http.StatusOK))
	})
})
