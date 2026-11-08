package app

import (
	"testing"

	"github.com/brandsrx/supay/internal/adapters/siat"
	"github.com/brandsrx/supay/internal/config"
)

func TestFiscalServiceDoesNotFallbackToSandbox(t *testing.T) {
	c := &App{cfg: config.Config{StorageDriver: "none"}}
	if err := configureSIAT(c); err != nil {
		t.Fatal(err)
	}

	if got := c.fiscalService; got != nil {
		t.Fatalf("FiscalService() = %T; want nil without real credentials", got)
	}
}

func TestFiscalProviderSelectsWorkspaceMode(t *testing.T) {
	c := &App{cfg: config.Config{}}
	if err := configureSIAT(c); err != nil {
		t.Fatal(err)
	}

	if _, ok := c.siatProvider.(*siat.SandboxProvider); !ok {
		t.Fatalf("FiscalService() = %T; want tenant-aware provider", c.siatProvider)
	}
}
