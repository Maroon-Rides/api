package gateway

import (
	"testing"

	"github.com/bwees/gusset"
	"github.com/bwees/gusset/gussettest"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/MaroonRides/api/apps/gateway/app"
	"github.com/MaroonRides/api/apps/gateway/config"
	"github.com/MaroonRides/api/test"
)

func TestGateway(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Medium Gateway Suite")
}

// Postgres boots once for this suite; each spec gets its own database via test.CreateDatabase.
var _ = SynchronizedBeforeSuite(test.StartBackends, test.UseBackends)

var _ = SynchronizedAfterSuite(func() {}, test.StopBackends)

func startGateway() *gussettest.App {
	return gussettest.New(GinkgoTB(), app.New, gussettest.Options[config.Config]{
		Config: func(c *config.Config) { c.DB.URL = gusset.Secret(test.CreateDatabase()) },
	})
}
