package postgres

import (
	"context"
	"encoding/json"

	"github.com/brandsrx/supay/internal/domain"
	"github.com/brandsrx/supay/internal/ports"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

type SandboxStore struct{ db *gorm.DB }

func NewSandboxStore(db *gorm.DB) *SandboxStore { return &SandboxStore{db: db} }
func (s *SandboxStore) PutSandboxRecord(ctx context.Context, tenant, kind, key string, r ports.SandboxRecord) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return s.db.WithContext(ctx).Exec("INSERT INTO sandbox_records(tenant_id,kind,key,data) VALUES (?,?,?,?) ON CONFLICT DO NOTHING", tenant, kind, key, datatypes.JSON(data)).Error
}
func (s *SandboxStore) GetSandboxRecord(ctx context.Context, tenant, kind, key string) (ports.SandboxRecord, error) {
	var row struct{ Data datatypes.JSON }
	var result ports.SandboxRecord
	err := s.db.WithContext(ctx).Table("sandbox_records").Where("tenant_id = ? AND kind = ? AND key = ?", tenant, kind, key).Take(&row).Error
	if err != nil {
		return result, repositoryError(err)
	}
	err = json.Unmarshal(row.Data, &result)
	return result, err
}
func (s *SandboxStore) TransitionSandboxRecord(ctx context.Context, tenant, kind, key string, from, to int) (ports.SandboxRecord, error) {
	result := s.db.WithContext(ctx).Exec("UPDATE sandbox_records SET data = jsonb_set(data, '{state}', to_jsonb(?::integer)) WHERE tenant_id = ? AND kind = ? AND key = ? AND (data->>'state')::integer = ?", to, tenant, kind, key, from)
	if result.Error != nil {
		return ports.SandboxRecord{}, result.Error
	}
	if result.RowsAffected == 0 {
		return ports.SandboxRecord{}, domain.NewConflictError("transición sandbox inválida o documento inexistente")
	}
	return s.GetSandboxRecord(ctx, tenant, kind, key)
}
