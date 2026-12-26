package config

import "testing"

func TestProductionRequiresSecrets(t *testing.T) {
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", "")
	if _, err := Load(); err == nil {
		t.Fatal("started without a database URL")
	}
	t.Setenv("DATABASE_URL", "postgres://db.example.com/ledgerly")
	if _, err := Load(); err == nil {
		t.Fatal("started without a signing key")
	}
	t.Setenv("JWT_SECRET", "too-short")
	if _, err := Load(); err == nil {
		t.Fatal("accepted a short key")
	}
	t.Setenv("JWT_SECRET", "a-long-enough-secret-for-the-test-only")
	cfg, err := Load()
	if err != nil || cfg.MigrateOnStart || cfg.EphemeralSecret {
		t.Fatalf("%+v %v", cfg.MigrateOnStart, err)
	}
}

func TestDevelopmentDefaults(t *testing.T) {
	for _, k := range []string{"APP_ENV", "DATABASE_URL", "JWT_SECRET", "MIGRATE_ON_START", "AUTH_RATE_PER_MINUTE"} {
		t.Setenv(k, "")
	}
	cfg, err := Load()
	if err != nil || !cfg.EphemeralSecret || len(cfg.JWTSecret) != 32 || !cfg.MigrateOnStart {
		t.Fatalf("unexpected defaults: %v", err)
	}
}
