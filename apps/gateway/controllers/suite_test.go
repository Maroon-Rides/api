package controllers_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	"github.com/bwees/gusset/web"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestControllers(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Controllers Suite")
}

// start serves only the given components, so a spec needs no database.
func start(constructors ...any) *gussettest.App {
	return gussettest.New(GinkgoTB(), func(struct{}) gusset.App {
		return gusset.App{Modules: []gusset.Module{web.Module(web.Config{}), {Name: "test", Layers: gusset.Layers{"all": constructors}}}}
	})
}

func postJSON(app *gussettest.App, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return app.Visitor().Send(req)
}
