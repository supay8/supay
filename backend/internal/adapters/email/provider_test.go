package emailprovider

import (
	"testing"
	"time"
)

func TestFactoryDefaultsToAzureAndPreservesExplicitSMTP(t *testing.T) {
	cfg := Config{SMTP: SMTPConfig{Username: "smtp-user", Password: "entra-secret", From: "billing@example.com"}}
	sender, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	azure, ok := sender.(*AzureProvider)
	if !ok {
		t.Fatalf("default provider=%T", sender)
	}
	if azure.smtp.cfg.Host != AzureSMTPHost || azure.smtp.cfg.Port != 587 || azure.smtp.cfg.Auth != "login" {
		t.Fatal("Azure protocol requirements not enforced")
	}
	cfg.Provider = SMTP
	cfg.SMTP.Host = "smtp.example.com"
	cfg.SMTP.Port = 465
	cfg.SMTP.Auth = "plain"
	if sender, err = New(cfg); err != nil {
		t.Fatal(err)
	} else if _, ok = sender.(*SMTPProvider); !ok {
		t.Fatalf("SMTP provider=%T", sender)
	}
	cfg.Provider = "typo"
	if _, err := New(cfg); err == nil {
		t.Fatal("unknown provider accepted")
	}
	for _, tc := range []struct{ provider, host, want string }{{"", "", Azure}, {"", AzureSMTPHost, Azure}, {"", "smtp.example.com", SMTP}, {" azure ", "smtp.example.com", Azure}, {"SMTP", "", SMTP}} {
		if got := ResolveProvider(tc.provider, tc.host); got != tc.want {
			t.Fatalf("resolve(%q,%q)=%q", tc.provider, tc.host, got)
		}
	}
}

func TestAzureRejectsInvalidConfigurationWithoutConnecting(t *testing.T) {
	valid := SMTPConfig{Username: "smtp-user", Password: "entra-secret", From: "billing@example.com"}
	for _, tc := range []struct {
		name   string
		change func(*SMTPConfig)
	}{
		{"foreign endpoint", func(c *SMTPConfig) { c.Host = "smtp.other.com" }},
		{"wrong port", func(c *SMTPConfig) { c.Port = 25 }},
		{"plain authentication", func(c *SMTPConfig) { c.Auth = "plain" }},
		{"missing username", func(c *SMTPConfig) { c.Username = "" }},
		{"missing secret", func(c *SMTPConfig) { c.Password = "" }},
		{"invalid sender", func(c *SMTPConfig) { c.From = "bad" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := valid
			tc.change(&cfg)
			if _, err := NewAzure(cfg); err == nil {
				t.Fatal("invalid Azure configuration accepted")
			}
		})
	}
	cfg := valid
	cfg.Timeout = time.Second
	if _, err := NewAzure(cfg); err != nil {
		t.Fatal(err)
	}
}
