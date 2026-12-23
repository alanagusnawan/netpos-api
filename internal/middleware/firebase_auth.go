package middleware

import (
	"context"
	"strings"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/netpos/kasir-api/internal/config"
	"github.com/rs/zerolog/log"
	"google.golang.org/api/option"
)

// FirebaseAuth verifies Firebase ID tokens when FirebaseEnabled is true.
// When disabled (local development), it sets a default development admin context.
func FirebaseAuth(cfg *config.Config) fiber.Handler {
	return FirebaseAuthWithPool(cfg, nil)
}

// FirebaseAuthWithPool verifies Firebase ID tokens and resolves the user_id and role
// from PostgreSQL when a pool is provided. Never fails open if FirebaseEnabled is true.
func FirebaseAuthWithPool(cfg *config.Config, pool *pgxpool.Pool) fiber.Handler {
	var authClient *auth.Client
	var initErr error
	if cfg.FirebaseEnabled {
		app, err := firebase.NewApp(context.Background(), nil, option.WithCredentialsFile(cfg.FirebaseCreds))
		if err != nil {
			initErr = err
			log.Error().Err(err).Msg("failed to initialize firebase app")
		} else {
			authClient, initErr = app.Auth(context.Background())
			if initErr != nil {
				log.Error().Err(initErr).Msg("failed to initialize firebase auth client")
			}
		}
	}

	return func(c *fiber.Ctx) error {
		if !cfg.FirebaseEnabled {
			// Development bypass only when Firebase is explicitly disabled
			c.Locals("user_id", int64(1))
			c.Locals("role", "admin")
			return c.Next()
		}

		// Fail closed: never bypass auth when FirebaseEnabled is true
		if authClient == nil || initErr != nil {
			return c.Status(fiber.StatusServiceUnavailable).JSON(fiber.Map{
				"error": "authentication service unavailable",
			})
		}

		header := c.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing bearer token"})
		}

		tokenStr := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
		if tokenStr == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing bearer token"})
		}

		token, err := authClient.VerifyIDToken(c.Context(), tokenStr)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid token"})
		}

		c.Locals("firebase_uid", token.UID)

		if pool != nil {
			email, _ := token.Claims["email"].(string)
			var userID int64
			var role string
			var isActive bool
			err := pool.QueryRow(c.Context(), `
				SELECT id, COALESCE(role::text, 'kasir'), COALESCE(is_active, TRUE)
				FROM users
				WHERE firebase_uid = $1 OR ($2 <> '' AND email = $2)
				LIMIT 1
			`, token.UID, email).Scan(&userID, &role, &isActive)
			if err != nil {
				return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user not registered"})
			}
			if !isActive {
				return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "user account is inactive"})
			}
			c.Locals("user_id", userID)
			c.Locals("role", role)
		}

		return c.Next()
	}
}
