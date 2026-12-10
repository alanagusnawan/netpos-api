package middleware

import (
	"context"
	"strings"

	firebase "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/auth"
	"github.com/gofiber/fiber/v2"
	"github.com/netpos/kasir-api/internal/config"
	"google.golang.org/api/option"
)

func FirebaseAuth(cfg *config.Config) fiber.Handler {
	var authClient *auth.Client
	if cfg.FirebaseEnabled {
		app, err := firebase.NewApp(context.Background(), nil, option.WithCredentialsFile(cfg.FirebaseCreds))
		if err == nil {
			authClient, _ = app.Auth(context.Background())
		}
	}

	return func(c *fiber.Ctx) error {
		if !cfg.FirebaseEnabled || authClient == nil {
			// Development bypass when Firebase is disabled
			c.Locals("user_id", int64(1))
			c.Locals("role", "admin")
			return c.Next()
		}

		header := c.Get("Authorization")
		if !strings.HasPrefix(header, "Bearer ") {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "missing bearer token"})
		}

		tokenStr := strings.TrimPrefix(header, "Bearer ")
		token, err := authClient.VerifyIDToken(c.Context(), tokenStr)
		if err != nil {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid token"})
		}

		c.Locals("firebase_uid", token.UID)
		return c.Next()
	}
}
