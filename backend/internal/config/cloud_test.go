package config

import (
	"testing"
	"time"
)

func TestCloudProvisioningConfigIsRequiredOnlyForCloudAPI(t *testing.T) {
	cfg := Config{DeploymentMode: "selfhosted", RunMode: RunModeBoth}
	if err := cfg.ValidateCloudProvisioning(); err != nil {
		t.Fatal(err)
	}
	cfg.DeploymentMode = "cloud"
	if err := cfg.ValidateCloudProvisioning(); err == nil {
		t.Fatal("missing provisioning identity accepted")
	}
	cfg.CloudProvisioning = CloudProvisioningConfig{Audience: "https://api.example.com", ServiceAccount: "supay-cloud@project.iam.gserviceaccount.com"}
	if err := cfg.ValidateCloudProvisioning(); err != nil {
		t.Fatal(err)
	}
	cfg.CloudProvisioning.Audience = "http://api.example.com"
	if err := cfg.ValidateCloudProvisioning(); err == nil {
		t.Fatal("plaintext audience accepted")
	}
	if cfg.ShutdownTimeout() != 8*time.Second {
		t.Fatal("cloud shutdown budget")
	}
	cfg.DeploymentMode = "selfhosted"
	if cfg.ShutdownTimeout() != 30*time.Second {
		t.Fatal("self-hosted shutdown changed")
	}
}
