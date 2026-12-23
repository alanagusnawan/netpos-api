package middleware

import (
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
)

var (
	permMu sync.RWMutex
	// rolePermissions defines the RBAC matrix for non-admin roles.
	// admin and owner have full access to all permissions.
	rolePermissions = map[string]map[string]bool{
		"manager": {
			"product.view": true, "product.create": true, "product.update": true, "product.delete": true,
			"inventory.view": true, "inventory.adjust": true, "inventory.transfer": true, "inventory.opname": true,
			"customer.view": true, "customer.create": true, "customer.update": true,
			"shift.view": true, "shift.open": true, "shift.close": true,
			"transaction.view": true, "transaction.create": true, "transaction.void": true, "transaction.refund": true,
			"accounting.view": true, "accounting.create": true, "report.view": true, "expense.view": true, "expense.create": true,
			"wholesale.view": true, "wholesale.create": true,
		},
		"cashier": {
			"product.view":   true,
			"inventory.view": true,
			"customer.view":  true, "customer.create": true, "customer.update": true,
			"shift.view": true, "shift.open": true, "shift.close": true,
			"transaction.view": true, "transaction.create": true,
		},
		"warehouse": {
			"product.view":   true,
			"inventory.view": true, "inventory.adjust": true, "inventory.transfer": true,
		},
	}
)

// SetRolePermission updates an in-memory permission grant for a role at runtime.
func SetRolePermission(role, perm string, allowed bool) {
	role = strings.ToLower(strings.TrimSpace(role))
	perm = strings.TrimSpace(perm)
	if role == "" || perm == "" {
		return
	}
	permMu.Lock()
	defer permMu.Unlock()
	if _, ok := rolePermissions[role]; !ok {
		rolePermissions[role] = make(map[string]bool)
	}
	rolePermissions[role][perm] = allowed
}

// RequirePermission enforces role-based access control for the given permission key.
func RequirePermission(perm string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		role, _ := c.Locals("role").(string)
		role = strings.ToLower(strings.TrimSpace(role))

		if role == "" {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"error": "unauthorized: missing role",
			})
		}

		if role == "admin" || role == "owner" {
			return c.Next()
		}

		permMu.RLock()
		perms, ok := rolePermissions[role]
		allowed := ok && perms[perm]
		permMu.RUnlock()

		if !allowed {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"error": "forbidden: insufficient permissions",
			})
		}

		return c.Next()
	}
}
