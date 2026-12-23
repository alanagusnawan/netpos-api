package config

import "testing"

func TestLoadDefaultsAndOverrides(t *testing.T) {
	t.Setenv("APP_PORT", "9090")
	t.Setenv("FIREBASE_ENABLED", "true")
	t.Setenv("DB_MAX_CONNS", "30")

	cfg := Load()
	if cfg.AppPort != "9090" {
		t.Fatalf("got AppPort=%q, want 9090", cfg.AppPort)
	}
	if !cfg.FirebaseEnabled {
		t.Fatalf("got FirebaseEnabled=false, want true")
	}
	if cfg.DBMaxConNS != 30 {
		t.Fatalf("got DBMaxConNS=%d, want 30", cfg.DBMaxConNS)
	}
}
