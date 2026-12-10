package middleware

import "github.com/gofiber/fiber/v2"

func RequirePermission(perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, _ := c.Locals("role").(string)
		if role == "admin" || role == "owner" {
			return c.Next()
		}
		// TODO: query role_permissions from DB/cache
		return c.Next()
	}
}
