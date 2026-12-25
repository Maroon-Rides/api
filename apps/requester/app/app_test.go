package app_test

import (
	"os"
	"os/exec"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestApp(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Requester App Suite")
}

var _ = Describe("requester", Label("unit"), func() {
	// A started requester calls the bus API, so this runs a command, which builds and checks every component.
	It("builds", func() {
		command := exec.CommandContext(GinkgoT().Context(), "go", "run", "github.com/MaroonRides/api/apps/requester", "help")
		command.Env = append(os.Environ(), "DATABASE_URL=postgres://unused")
		output, err := command.CombinedOutput()
		Expect(err).NotTo(HaveOccurred(), string(output))
	})
})
