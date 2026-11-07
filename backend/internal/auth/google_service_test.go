package auth

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/api/idtoken"
)

func TestGoogleServiceIdentityRequiresVerifiedAuthorizedAccount(t *testing.T) {
	const account = "supay-cloud@project.iam.gserviceaccount.com"
	for _, tc := range []struct {
		name, issuer, email string
		verified            any
		invalid             bool
		wantOK              bool
	}{
		{"authorized", "https://accounts.google.com", account, true, false, true},
		{"wrong account", "https://accounts.google.com", "other@project.iam.gserviceaccount.com", true, false, false},
		{"unverified", "https://accounts.google.com", account, false, false, false},
		{"string verified", "https://accounts.google.com", account, "true", false, false},
		{"wrong issuer", "https://attacker.example", account, true, false, false},
		{"signature audience or expiry rejected", "https://accounts.google.com", account, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			verifier := GoogleServiceVerifier{validate: func(_ context.Context, token, audience string) (*idtoken.Payload, error) {
				if token != "signed" || audience != "https://api.example.com" {
					t.Fatal("wrong verification parameters")
				}
				if tc.invalid {
					return nil, errors.New("invalid")
				}
				return &idtoken.Payload{Issuer: tc.issuer, Subject: "service-account-id", Claims: map[string]any{"email": tc.email, "email_verified": tc.verified}}, nil
			}}
			err := verifier.VerifyServiceIdentity(context.Background(), "signed", "https://api.example.com", account)
			if (err == nil) != tc.wantOK {
				t.Fatalf("err=%v", err)
			}
		})
	}
	if err := (GoogleServiceVerifier{}).VerifyServiceIdentity(context.Background(), "token", "", account); err == nil {
		t.Fatal("empty audience accepted")
	}
}
