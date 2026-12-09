package busapi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

const backendCookie = "TSAGGIESPIRIT"

// The broken backend sends the standard IIS 404 page; only its status line names the cause.
const noTenantStatus = "404 A tenant could not be found for this address"

// upstream stands in for the AggieSpirit load balancer. Each request goes to the backend that
// the next entry of backends names; true is a healthy backend, false a broken one.
type upstream struct {
	mu            sync.Mutex
	backends      []bool
	sessionReads  int
	sessionCookie []string
	apiCalls      int
	apiDelay      time.Duration
	sessionDelay  time.Duration
}

// wait pauses a handler for the delay, then clears the delay so the next request is fast.
func (u *upstream) wait(r *http.Request, delay *time.Duration) bool {
	u.mu.Lock()
	d := *delay
	*delay = 0
	u.mu.Unlock()
	select {
	case <-time.After(d):
		return true
	case <-r.Context().Done():
		return false
	}
}

func (u *upstream) nextBackendHealthy() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	if len(u.backends) == 0 {
		return true
	}
	healthy := u.backends[0]
	u.backends = u.backends[1:]
	return healthy
}

type upstreamCounts struct {
	sessionReads  int
	sessionCookie []string
	apiCalls      int
}

func (u *upstream) snapshot() upstreamCounts {
	u.mu.Lock()
	defer u.mu.Unlock()
	return upstreamCounts{
		sessionReads:  u.sessionReads,
		sessionCookie: append([]string(nil), u.sessionCookie...),
		apiCalls:      u.apiCalls,
	}
}

func (u *upstream) RoundTrip(r *http.Request) (*http.Response, error) {
	if !u.nextBackendHealthy() {
		u.mu.Lock()
		u.record(r)
		u.mu.Unlock()
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Status:     noTenantStatus,
			Header:     http.Header{},
			Body:       io.NopCloser(strings.NewReader("<title>404 - File or directory not found.</title>")),
			Request:    r,
		}, nil
	}
	return http.DefaultTransport.RoundTrip(r)
}

func (u *upstream) record(r *http.Request) {
	if r.URL.Path == sessionPage {
		u.sessionReads++
		u.sessionCookie = append(u.sessionCookie, r.Header.Get("Cookie"))
		return
	}
	u.apiCalls++
}

func (u *upstream) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(sessionPage, func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.record(r)
		u.mu.Unlock()
		if !u.wait(r, &u.sessionDelay) {
			return
		}
		http.SetCookie(w, &http.Cookie{Name: backendCookie, Value: "healthy", Path: "/"})
		io.WriteString(w, landingPage(testToken))
	})
	mux.HandleFunc(pathActiveRoutes, func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.record(r)
		u.mu.Unlock()
		if !u.wait(r, &u.apiDelay) {
			return
		}
		w.Header().Set("Content-Type", contentTypeJSON)
		io.WriteString(w, `[]`)
	})
	return mux
}

const (
	testProbeTimeout = 50 * time.Millisecond
	testCallTimeout  = 200 * time.Millisecond
	slowerThanCall   = time.Second
)

func newUpstreamClient(u *upstream) *Client {
	server := httptest.NewServer(u.handler())
	DeferCleanup(server.Close)
	return NewClient(ClientConfig{
		BaseURL:      server.URL,
		HTTPClient:   &http.Client{Transport: u, Timeout: testCallTimeout},
		ProbeTimeout: testProbeTimeout,
	})
}

const healthyCookie = backendCookie + "=healthy"

var _ = Describe("broken upstream backend", Label("unit"), func() {
	ctx := context.Background()

	It("starts a new session until the load balancer picks a healthy backend", func() {
		u := &upstream{backends: []bool{false, false, true}}
		client := newUpstreamClient(u)

		_, err := client.GetActiveRoutes(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(u.snapshot().sessionReads).To(Equal(3))
	})

	It("gives up after three sessions", func() {
		u := &upstream{backends: []bool{false, false, false, true}}
		client := newUpstreamClient(u)

		_, err := client.GetActiveRoutes(ctx)

		Expect(err).To(MatchError(ContainSubstring("tenant could not be found")))
		Expect(u.snapshot().sessionReads).To(Equal(3))
	})

	It("drops the backend cookie before it starts a new session", func() {
		u := &upstream{backends: []bool{true, false, true, true}}
		client := newUpstreamClient(u)

		_, err := client.GetActiveRoutes(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(u.snapshot().sessionCookie).To(Equal([]string{"", ""}))
	})

	It("keeps the session while the backend is healthy", func() {
		u := &upstream{}
		client := newUpstreamClient(u)

		for range 3 {
			_, err := client.GetActiveRoutes(ctx)
			Expect(err).NotTo(HaveOccurred())
		}

		Expect(u.snapshot().sessionReads).To(Equal(1))
		Expect(u.snapshot().apiCalls).To(Equal(3))
	})

	It("starts a new session when the session page does not answer in time", func() {
		u := &upstream{sessionDelay: slowerThanCall}
		client := newUpstreamClient(u)

		_, err := client.GetActiveRoutes(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(u.snapshot().sessionCookie).To(Equal([]string{"", ""}))
		Expect(u.snapshot().apiCalls).To(Equal(1))
	})

	It("keeps the session when a call is slow but the backend answers", func() {
		u := &upstream{apiDelay: slowerThanCall}
		client := newUpstreamClient(u)

		_, err := client.GetActiveRoutes(ctx)

		Expect(err).To(MatchError(ContainSubstring("Client.Timeout")))
		Expect(u.snapshot().sessionCookie).To(Equal([]string{"", healthyCookie}))
		Expect(u.snapshot().apiCalls).To(Equal(1))
	})

	It("starts a new session when a call is slow and the backend does not answer", func() {
		u := &upstream{apiDelay: slowerThanCall, backends: []bool{true, true, false, true, true}}
		client := newUpstreamClient(u)

		_, err := client.GetActiveRoutes(ctx)

		Expect(err).NotTo(HaveOccurred())
		Expect(u.snapshot().sessionCookie).To(Equal([]string{"", healthyCookie, ""}))
		Expect(u.snapshot().apiCalls).To(Equal(2))
	})

	It("does not retry when the caller cancels", func() {
		u := &upstream{apiDelay: time.Second}
		client := newUpstreamClient(u)
		callerCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
		DeferCleanup(cancel)

		_, err := client.GetActiveRoutes(callerCtx)

		Expect(err).To(MatchError(context.DeadlineExceeded))
		Expect(u.snapshot().apiCalls).To(Equal(1))
	})
})
