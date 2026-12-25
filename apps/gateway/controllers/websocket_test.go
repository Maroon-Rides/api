package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/gorilla/websocket"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("websocketClient", Label("unit"), func() {
	It("is dropped instead of blocking once its outbox is full", func() {
		accepted := make(chan *websocket.Conn, 1)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			Expect(err).NotTo(HaveOccurred())
			accepted <- conn
		}))
		DeferCleanup(server.Close)
		conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http"), nil)
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(conn.Close)

		// No write loop runs, so nothing drains the outbox.
		client := newWebsocketClient(<-accepted)
		for range clientOutboxSize {
			Expect(client.Send("queued")).To(Succeed())
		}

		Expect(client.Send("overflow")).To(MatchError(errClientTooSlow))
		Expect(client.Send("after")).To(MatchError(errClientClosed))
	})
})
