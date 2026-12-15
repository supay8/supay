package usecase

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strconv"
	"strings"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"github.com/google/uuid"
)

type ApiKeyUsecase struct {
	companyRepo ports.CompanyRepository
	apiKeyRepo  ports.APIKeyRepository
	bootstrap   ports.CompanyBootstrap
	hasher      ports.SecretHasher
}

func NewApiKeyUsecase(companyRepo ports.CompanyRepository, apiKeyRepo ports.APIKeyRepository, bootstrap ports.CompanyBootstrap, hasher ports.SecretHasher) *ApiKeyUsecase {
	return &ApiKeyUsecase{companyRepo: companyRepo, apiKeyRepo: apiKeyRepo, bootstrap: bootstrap, hasher: hasher}
}

type CreateApiKeyRequest struct {
	Name string `json:"name"`
}

type CreateApiKeyResponse struct {
	APIKey    string `json:"apiKey"`
	KeyPrefix string `json:"keyPrefix"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"createdAt"`
}

type ListApiKeyResponse struct {
	ID         string  `json:"id"`
	KeyPrefix  string  `json:"keyPrefix"`
	Name       string  `json:"name"`
	IsActive   bool    `json:"isActive"`
	LastUsedAt *string `json:"lastUsedAt,omitempty"`
	CreatedAt  string  `json:"createdAt"`
}

func (uc *ApiKeyUsecase) Generate(tenantID, name string) (string, *domain.ApiKey, error) {
	maxKeys, err := uc.apiKeyRepo.MaxActiveKeys(tenantID)
	if err != nil {
		return "", nil, err
	}

	existingKeys, err := uc.apiKeyRepo.ListByTenant(tenantID)
	if err != nil {
		return "", nil, err
	}
	activeCount := 0
	for _, k := range existingKeys {
		if k.IsActive {
			activeCount++
		}
	}
	if activeCount >= maxKeys {
		return "", nil, domain.NewConflictError("límite de API keys alcanzado (" + strconv.Itoa(maxKeys) + ")")
	}

	company, err := uc.companyRepo.GetByID(tenantID)
	if err != nil {
		return "", nil, err
	}
	env := "live"
	if company.Sandbox {
		env = "test"
	}

	prefixBytes := make([]byte, 4)
	if _, err := rand.Read(prefixBytes); err != nil {
		return "", nil, err
	}
	prefix := "sup_" + env + "_" + hex.EncodeToString(prefixBytes)

	secretBytes := make([]byte, 16)
	if _, err := rand.Read(secretBytes); err != nil {
		return "", nil, err
	}
	secret := hex.EncodeToString(secretBytes)

	plain := prefix + "_" + secret

	hash, err := uc.hasher.Hash(plain)
	if err != nil {
		return "", nil, err
	}

	key := &domain.ApiKey{
		CompanyId: tenantID,
		KeyHash:   hash,
		KeyPrefix: prefix,
		Name:      name,
		Scopes:    []string{"read", "write"},
		IsActive:  true,
	}

	if err := uc.apiKeyRepo.Create(key); err != nil {
		return "", nil, err
	}

	return plain, key, nil
}

func (uc *ApiKeyUsecase) Create(req CreateApiKeyRequest, tenantID string) (CreateApiKeyResponse, error) {
	plain, key, err := uc.Generate(tenantID, req.Name)
	if err != nil {
		return CreateApiKeyResponse{}, err
	}
	return CreateApiKeyResponse{
		APIKey:    plain,
		KeyPrefix: key.KeyPrefix,
		ID:        key.ID,
		Name:      key.Name,
		CreatedAt: key.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}, nil
}

func (uc *ApiKeyUsecase) List(tenantID string) ([]ListApiKeyResponse, error) {
	keys, err := uc.apiKeyRepo.ListByTenant(tenantID)
	if err != nil {
		return nil, err
	}
	resp := make([]ListApiKeyResponse, 0, len(keys))
	for _, k := range keys {
		var lastUsed string
		if k.LastUsedAt != nil {
			lastUsed = k.LastUsedAt.Format("2006-01-02T15:04:05Z07:00")
		}
		resp = append(resp, ListApiKeyResponse{
			ID:         k.ID,
			KeyPrefix:  k.KeyPrefix,
			Name:       k.Name,
			IsActive:   k.IsActive,
			LastUsedAt: &lastUsed,
			CreatedAt:  k.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}
	return resp, nil
}

func (uc *ApiKeyUsecase) Revoke(tenantID, keyID string) error {
	return uc.apiKeyRepo.Deactivate(keyID, tenantID)
}

type BootstrapCompanyRequest struct {
	RegisterCompanyRequest
}

type BootstrapCompanyResponse struct {
	Company   *domain.Company `json:"company"`
	APIKey    string          `json:"apiKey,omitempty"`
	KeyPrefix string          `json:"keyPrefix,omitempty"`
	KeyID     string          `json:"keyId,omitempty"`
}

func (uc *ApiKeyUsecase) BootstrapCompany(req BootstrapCompanyRequest) (BootstrapCompanyResponse, error) {
	company, err := prepareBootstrapCompany(req)
	if err != nil {
		return BootstrapCompanyResponse{}, err
	}
	var result BootstrapCompanyResponse
	err = uc.bootstrap.WithinTransaction(func(companies ports.CompanyRepository, keys ports.APIKeyRepository) error {
		var createErr error
		result, createErr = uc.bootstrapCompany(company, companies, keys)
		return createErr
	})
	if err != nil {
		return BootstrapCompanyResponse{}, bootstrapError(err)
	}
	return result, nil
}

// ProvisionCloudCompany returns the existing company on retries without creating
// another key or replaying a plaintext secret. Keys can be managed by a member.
func (uc *ApiKeyUsecase) ProvisionCloudCompany(ctx context.Context, req BootstrapCompanyRequest) (BootstrapCompanyResponse, bool, error) {
	company, err := prepareBootstrapCompany(req)
	if err != nil {
		return BootstrapCompanyResponse{}, false, err
	}
	if company.AuthOrganizationID == "" {
		return BootstrapCompanyResponse{}, false, domain.NewBadRequestError("auth_organization_id es obligatorio en cloud")
	}
	bootstrap, ok := uc.bootstrap.(ports.CloudCompanyBootstrap)
	if !ok {
		return BootstrapCompanyResponse{}, false, errors.New("cloud company bootstrap no configurado")
	}
	var result BootstrapCompanyResponse
	created := false
	err = bootstrap.WithinOrganizationTransaction(ctx, company.AuthOrganizationID, func(existing *domain.Company, companies ports.CompanyRepository, keys ports.APIKeyRepository) error {
		if existing != nil {
			if existing.Sandbox != company.Sandbox || (!company.Sandbox && existing.Nit != company.Nit) {
				return domain.NewConflictError("la organización ya está vinculada a otro nit")
			}
			result.Company = existing
			return nil
		}
		var createErr error
		result, createErr = uc.bootstrapCompany(company, companies, keys)
		created = createErr == nil
		return createErr
	})
	if err != nil {
		return BootstrapCompanyResponse{}, false, bootstrapError(err)
	}
	return result, created, nil
}

func prepareBootstrapCompany(req BootstrapCompanyRequest) (*domain.Company, error) {
	req.Nit = strings.TrimSpace(req.Nit)
	req.BusinessName = strings.TrimSpace(req.BusinessName)
	if req.Sandbox && req.Nit == "" {
		n, err := rand.Int(rand.Reader, new(big.Int).Exp(big.NewInt(10), big.NewInt(14), nil))
		if err != nil {
			return nil, err
		}
		req.Nit = "9" + fmt.Sprintf("%014s", n.String())
	}
	if req.Nit == "" {
		return nil, domain.NewBadRequestError("el nit es obligatorio para operar con SIAT")
	}
	if nit, err := strconv.ParseInt(req.Nit, 10, 64); err != nil || nit <= 0 {
		return nil, domain.NewBadRequestError("el nit debe ser un número positivo válido")
	}
	if req.BusinessName == "" {
		return nil, domain.NewBadRequestError("el nombre de la empresa es obligatorio")
	}

	company := &domain.Company{
		Sandbox:               req.Sandbox,
		Nit:                   req.Nit,
		BusinessName:          req.BusinessName,
		AuthOrganizationID:    strings.TrimSpace(req.AuthOrganizationID),
		Ambiente:              req.Ambiente,
		Modalidad:             req.Modalidad,
		UsuarioSiat:           req.UsuarioSiat,
		Municipio:             req.Municipio,
		Direccion:             req.Direccion,
		Telefono:              req.Telefono,
		CodigoActividad:       req.CodigoActividad,
		PiePagina:             req.PiePagina,
		CertificateWebhookURL: strings.TrimSpace(req.CertificateWebhookURL),
		InvoiceEmailEnabled:   req.InvoiceEmailEnabled,
	}

	if company.Sandbox {
		company.Ambiente = domain.EnvironmentPiloto
		if company.Municipio == "" {
			company.Municipio = "La Paz"
		}
		if company.Direccion == "" {
			company.Direccion = "Dirección de prueba"
		}
		if company.CodigoActividad == nil {
			activity := "101010"
			company.CodigoActividad = &activity
		}
	}
	if company.Ambiente == "" {
		company.Ambiente = domain.EnvironmentPiloto
	}
	if company.UsuarioSiat == "" {
		company.UsuarioSiat = "SUPAY"
	}
	if company.Modalidad == 0 {
		company.Modalidad = 1
	}
	if company.AuthOrganizationID != "" {
		if err := uuid.Validate(company.AuthOrganizationID); err != nil {
			return nil, domain.NewBadRequestError("auth_organization_id debe ser un UUID válido")
		}
		company.AuthOrganizationID = uuid.MustParse(company.AuthOrganizationID).String()
	}

	if company.Ambiente != domain.EnvironmentPiloto && company.Ambiente != domain.EnvironmentProduccion {
		return nil, domain.NewBadRequestError("el ambiente debe ser PILOTO o PRODUCCION")
	}
	if !validModalidad(company.Modalidad) {
		return nil, domain.NewBadRequestError("la modalidad debe ser 1 (electrónica) o 2 (computarizada)")
	}
	if !validWebhookURL(company.CertificateWebhookURL) {
		return nil, domain.NewBadRequestError("certificate_webhook_url debe ser una URL HTTP(S) válida")
	}
	return company, nil
}

func (uc *ApiKeyUsecase) bootstrapCompany(company *domain.Company, companies ports.CompanyRepository, keys ports.APIKeyRepository) (BootstrapCompanyResponse, error) {
	if err := companies.Create(company); err != nil {
		return BootstrapCompanyResponse{}, err
	}
	plain, key, err := NewApiKeyUsecase(companies, keys, nil, uc.hasher).Generate(company.ID, "default")
	if err != nil {
		return BootstrapCompanyResponse{}, err
	}
	return BootstrapCompanyResponse{Company: company, APIKey: plain, KeyPrefix: key.KeyPrefix, KeyID: key.ID}, nil
}

func bootstrapError(err error) error {
	if errors.Is(err, domain.ErrCompanyNitConflict) {
		return domain.NewConflictError("ya existe una empresa registrada con este nit")
	}
	return err
}
