package http

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/usecase"
)

type CloudCompanyProvisioner interface {
	ProvisionCloudCompany(context.Context, usecase.BootstrapCompanyRequest) (usecase.BootstrapCompanyResponse, bool, error)
}

type ServiceIdentityVerifier interface {
	VerifyServiceIdentity(context.Context, string, string, string) error
}

// NewCloudProvisioningHandler is wired exclusively by the cloud composition
// root. Service authentication is independent from tenant/user authentication.
func NewCloudProvisioningHandler(provisioner CloudCompanyProvisioner, verifier ServiceIdentityVerifier, audience, serviceAccount string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if provisioner == nil || verifier == nil || audience == "" || serviceAccount == "" {
			WriteErrorBody(w, http.StatusServiceUnavailable, CodeInternal, "aprovisionamiento no configurado")
			return
		}
		bearer := strings.Fields(r.Header.Get("Authorization"))
		if len(bearer) != 2 || !strings.EqualFold(bearer[0], "Bearer") {
			WriteErrorBody(w, http.StatusUnauthorized, CodeUnauthorized, "identidad de servicio requerida")
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		err := verifier.VerifyServiceIdentity(ctx, bearer[1], audience, serviceAccount)
		cancel()
		if err != nil {
			WriteErrorBody(w, http.StatusUnauthorized, CodeUnauthorized, "identidad de servicio inválida")
			return
		}
		var input struct {
			OrganizationID string                 `json:"auth_organization_id"`
			Nit            string                 `json:"nit"`
			BusinessName   string                 `json:"business_name"`
			Ambiente       domain.SiatEnvironment `json:"ambiente"`
			Modalidad      int                    `json:"modalidad"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&input); err != nil {
			RespondValidation(w, "payload JSON inválido")
			return
		}
		if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
			RespondValidation(w, "se requiere un único objeto JSON")
			return
		}
		result, created, err := provisioner.ProvisionCloudCompany(r.Context(), usecase.BootstrapCompanyRequest{
			RegisterCompanyRequest: usecase.RegisterCompanyRequest{
				AuthOrganizationID: input.OrganizationID, Nit: input.Nit,
				BusinessName: input.BusinessName, Ambiente: input.Ambiente, Modalidad: input.Modalidad,
			},
		})
		if err != nil {
			RespondError(w, err)
			return
		}
		slog.Info("cloud: empresa aprovisionada", "company_id", result.Company.ID, "auth_organization_id", result.Company.AuthOrganizationID, "created", created)
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		WriteJSON(w, status, result)
	}
}
