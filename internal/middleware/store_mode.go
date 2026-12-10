package middleware

import "github.com/gofiber/fiber/v2"

func RequireMode(allowed ...string) fiber.Handler {
	allowedSet := make(map[string]bool, len(allowed))
	for _, m := range allowed {
		allowedSet[m] = true
	}
	return func(c *fiber.Ctx) error {
		mode, _ := c.Locals("store_mode").(string)
		if mode == "" || mode == "hybrid" || allowedSet[mode] {
			return c.Next()
		}
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
			"error": "feature not available in current store mode",
		})
	}
}
