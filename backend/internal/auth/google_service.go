package auth

import (
	"context"
	"errors"
	"strings"

	"google.golang.org/api/idtoken"
)

// GoogleServiceVerifier authenticates a specific Google service identity, not
// end-user access tokens. No service account keys are stored in the backend.
type GoogleServiceVerifier struct {
	validate func(context.Context, string, string) (*idtoken.Payload, error)
}

func (v GoogleServiceVerifier) VerifyServiceIdentity(ctx context.Context, token, audience, serviceAccount string) error {
	if token == "" || audience == "" || serviceAccount == "" {
		return errors.New("service identity no configurada")
	}
	validate := v.validate
	if validate == nil {
		validate = idtoken.Validate
	}
	payload, err := validate(ctx, token, audience)
	if err != nil {
		return errors.New("ID token inválido")
	}
	if payload == nil || (payload.Issuer != "https://accounts.google.com" && payload.Issuer != "accounts.google.com") || payload.Subject == "" {
		return errors.New("emisor de identidad inválido")
	}
	email, _ := payload.Claims["email"].(string)
	verified, _ := payload.Claims["email_verified"].(bool)
	if !verified || !strings.EqualFold(email, serviceAccount) {
		return errors.New("service account no autorizada")
	}
	return nil
}
