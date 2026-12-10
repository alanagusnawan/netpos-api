package config

import (
	"os"
	"strconv"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv          string
	AppPort         string
	StoreMode       string
	DatabaseURL     string
	DBMaxConNS      int32
	DBMinConns      int32
	FirebaseEnabled bool
	FirebaseCreds   string
	ONNXEnabled     bool
	ONNXModelPath   string
}

func Load() *Config {
	_ = godotenv.Load()

	maxConns, _ := strconv.Atoi(getEnv("DB_MAX_CONNS", "20"))
	minConns, _ := strconv.Atoi(getEnv("DB_MIN_CONNS", "2"))

	return &Config{
		AppEnv:          getEnv("APP_ENV", "development"),
		AppPort:         getEnv("APP_PORT", "8080"),
		StoreMode:       getEnv("STORE_MODE", "hybrid"),
		DatabaseURL:     getEnv("DATABASE_URL", "postgres://mac@localhost:5432/kasir_pos?sslmode=disable"),
		DBMaxConNS:      int32(maxConns),
		DBMinConns:      int32(minConns),
		FirebaseEnabled: getEnv("FIREBASE_ENABLED", "false") == "true",
		FirebaseCreds:   getEnv("FIREBASE_CREDENTIALS_FILE", "./firebase-service-account.json"),
		ONNXEnabled:     getEnv("ONNX_ENABLED", "false") == "true",
		ONNXModelPath:   getEnv("ONNX_MODEL_PATH", "./models/mobilenetv3.onnx"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
