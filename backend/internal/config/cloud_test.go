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

func TestEmailProviderDefaultsAndLegacySMTPConfiguration(t *testing.T) {
	t.Setenv("EMAIL_PROVIDER", "")
	t.Setenv("SMTP_HOST", "")
	t.Setenv("SMTP_AUTH", "")
	if got := Load().InvoiceEmail.Provider; got != "azure" {
		t.Fatalf("default provider=%q", got)
	}
	t.Setenv("SMTP_HOST", "smtp.legacy.example")
	if got := Load().InvoiceEmail.Provider; got != "smtp" {
		t.Fatalf("legacy provider=%q", got)
	}
	t.Setenv("EMAIL_PROVIDER", "azure")
	if got := Load().InvoiceEmail.Provider; got != "azure" {
		t.Fatalf("explicit provider=%q", got)
	}
}

func TestCloudEmailWorkerValidatesAzureCredentialsAndProvider(t *testing.T) {
	cfg := Config{DeploymentMode: "cloud", RunMode: RunModeEmailWorker, InvoiceEmail: InvoiceEmailConfig{
		Enabled: true, Provider: "azure", ProjectID: "project", Location: "southamerica-east1", Queue: "invoice-emails",
		WorkerURL: "https://worker.run.app", TaskServiceAccountEmail: "tasks@project.iam.gserviceaccount.com",
		From: "billing@example.com",
	}}
	if err := cfg.ValidateInvoiceEmail(); err == nil {
		t.Fatal("missing Azure credentials accepted")
	}
	cfg.InvoiceEmail.SMTPUsername = "smtp-user"
	cfg.InvoiceEmail.SMTPPassword = "entra-secret"
	if err := cfg.ValidateInvoiceEmail(); err != nil {
		t.Fatal(err)
	}
	cfg.InvoiceEmail.Provider = "misspelled"
	if err := cfg.ValidateInvoiceEmail(); err == nil {
		t.Fatal("unknown provider accepted")
	}
}
