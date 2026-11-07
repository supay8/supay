package database

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Cloud connections cross the public network to Neon. Reject opportunistic TLS
// modes (prefer/allow) as well as plaintext, without including credentials in errors.
func validateCloudTLS(dsn string) error {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errors.New("DATABASE_URL inválida")
	}
	if cfg.TLSConfig == nil {
		return errors.New("PostgreSQL cloud requiere TLS: configure sslmode=require o verify-full")
	}
	for _, fallback := range cfg.Fallbacks {
		if fallback.TLSConfig == nil {
			return errors.New("PostgreSQL cloud no permite fallback sin TLS: configure sslmode=require o verify-full")
		}
	}
	return nil
}

// golang-migrate holds a session advisory lock, which must use Neon's direct
// endpoint rather than its transaction pooler. Runtime connections are separate.
func ValidateMigrationConnection(dsn, mode string) error {
	if !strings.EqualFold(strings.TrimSpace(mode), "cloud") {
		return nil
	}
	if err := validateCloudTLS(dsn); err != nil {
		return err
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errors.New("DATABASE_URL inválida")
	}
	if strings.HasSuffix(cfg.Host, ".neon.tech") && strings.Contains(strings.Split(cfg.Host, ".")[0], "-pooler") {
		return errors.New("migraciones Neon requieren la conexión directa, sin -pooler en el hostname")
	}
	return nil
}
