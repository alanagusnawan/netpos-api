package middleware

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
)

func AuditLog() fiber.Handler {
	return AuditLogWithPool(nil)
}

func AuditLogWithPool(pool *pgxpool.Pool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		err := c.Next()
		if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
			userID, _ := c.Locals("user_id").(int64)
			status := c.Response().StatusCode()
			path := c.Path()
			method := c.Method()
			ip := c.IP()
			ua := c.Get("User-Agent")

			log.Info().
				Int64("user_id", userID).
				Str("method", method).
				Str("path", path).
				Int("status", status).
				Msg("audit")

			if pool != nil && status < fiber.StatusInternalServerError {
				entityType, entityID := parseEntityFromPath(path)
				action := method + " " + path
				var uidPtr *int64
				if userID > 0 {
					uidPtr = &userID
				}
				var eidPtr *int64
				if entityID > 0 {
					eidPtr = &entityID
				}
				go func() {
					ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
					defer cancel()
					_, _ = pool.Exec(ctx, `
						INSERT INTO audit_logs (user_id, action, entity_type, entity_id, ip_address, user_agent)
						VALUES ($1, $2, $3, $4, NULLIF($5, '')::inet, $6)
					`, uidPtr, action, entityType, eidPtr, ip, ua)
				}()
			}
		}
		return err
	}
}

func parseEntityFromPath(path string) (string, int64) {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	if len(parts) >= 2 && parts[0] == "api" {
		parts = parts[1:]
	}
	entityType := "system"
	if len(parts) > 0 && parts[0] != "" {
		entityType = parts[0]
	}
	var entityID int64
	for _, p := range parts[1:] {
		if id, err := strconv.ParseInt(p, 10, 64); err == nil && id > 0 {
			entityID = id
			break
		}
	}
	return entityType, entityID
}
