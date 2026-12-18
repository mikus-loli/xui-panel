package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/mhsanaei/3x-ui/v3/internal/database/model"
	"github.com/mhsanaei/3x-ui/v3/internal/web/service"
)

type fakeSubLinkProvider struct {
	links []string
}

func (f fakeSubLinkProvider) SubLinksForSubId(host, subId string) ([]string, error) {
	return f.links, nil
}

func (f fakeSubLinkProvider) LinksForClient(host string, inbound *model.Inbound, email string) []string {
	return f.links
}

func (f fakeSubLinkProvider) LinksForInbounds(host string, inbounds []*model.Inbound) []string {
	return f.links
}

// A link request can arrive as soon as the panel serves, so NewServer must install the provider.
func TestNewServerInstallsTheShareLinkProviderBeforeServing(t *testing.T) {
	service.RegisterSubLinkProvider(nil)
	t.Cleanup(func() { service.RegisterSubLinkProvider(nil) })

	NewServer(fakeSubLinkProvider{links: []string{"vless://example"}})

	links, err := (&service.InboundService{}).GetSubLinks("panel.example", "subid")
	if err != nil {
		t.Fatalf("the share-link provider must be installed before the panel serves: %v", err)
	}
	if len(links) != 1 || links[0] != "vless://example" {
		t.Fatalf("links = %v, want the provider's links", links)
	}
}

type fakeSubscriptionHandler struct {
	matched bool
}

func (f *fakeSubscriptionHandler) Matches(*http.Request) bool { return f.matched }

func (f *fakeSubscriptionHandler) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	_, _ = w.Write([]byte("subscription"))
}

func TestHandlerForDispatchesSubscriptionRequestsBeforeThePanel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.GET("/panel", func(c *gin.Context) { c.String(200, "panel") })

	handlerFor := (&Server{}).handlerFor(engine)
	rec := httptest.NewRecorder()
	handlerFor.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panel", nil))
	if rec.Body.String() != "panel" {
		t.Fatalf("panel response = %q", rec.Body.String())
	}

	sub := &fakeSubscriptionHandler{matched: true}
	s := &Server{}
	s.SetSubHandler(sub)
	handlerFor = s.handlerFor(engine)

	rec = httptest.NewRecorder()
	handlerFor.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/sub/abc", nil))
	if rec.Body.String() != "subscription" {
		t.Fatalf("subscription response = %q, want the subscription handler's body", rec.Body.String())
	}

	sub.matched = false
	rec = httptest.NewRecorder()
	handlerFor.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panel", nil))
	if rec.Body.String() != "panel" {
		t.Fatalf("non-matching request response = %q, want the panel's body", rec.Body.String())
	}
}
