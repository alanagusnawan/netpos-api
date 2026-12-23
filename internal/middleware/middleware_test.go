package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
	"github.com/netpos/kasir-api/internal/config"
)

func TestRequirePermission(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		perm       string
		wantStatus int
	}{
		{"missing role returns 401", "", "product.view", http.StatusUnauthorized},
		{"admin allowed system backup", "admin", "system.backup", http.StatusOK},
		{"owner allowed product delete", "owner", "product.delete", http.StatusOK},
		{"cashier allowed product view", "cashier", "product.view", http.StatusOK},
		{"cashier allowed transaction create", "cashier", "transaction.create", http.StatusOK},
		{"cashier forbidden product delete", "cashier", "product.delete", http.StatusForbidden},
		{"cashier forbidden system backup", "cashier", "system.backup", http.StatusForbidden},
		{"manager allowed product delete", "manager", "product.delete", http.StatusOK},
		{"manager forbidden system backup", "manager", "system.backup", http.StatusForbidden},
		{"unknown role forbidden", "guest", "product.view", http.StatusForbidden},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			app.Use(func(c *fiber.Ctx) error {
				if tc.role != "" {
					c.Locals("role", tc.role)
				}
				return c.Next()
			})
			app.Get("/test", RequirePermission(tc.perm), func(c *fiber.Ctx) error {
				return c.SendStatus(http.StatusOK)
			})

			req := httptest.NewRequest(http.MethodGet, "/test", nil)
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test error: %v", err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("got status %d, want %d", resp.StatusCode, tc.wantStatus)
			}
		})
	}
}

func TestFirebaseAuth_DevBypassAndFailClosed(t *testing.T) {
	t.Run("dev bypass when disabled", func(t *testing.T) {
		app := fiber.New()
		cfg := &config.Config{FirebaseEnabled: false}
		app.Get("/me", FirebaseAuth(cfg), func(c *fiber.Ctx) error {
			role, _ := c.Locals("role").(string)
			if role != "admin" {
				return c.SendStatus(http.StatusInternalServerError)
			}
			return c.SendStatus(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("got status %d, want 200", resp.StatusCode)
		}
	})

	t.Run("fail closed when enabled with bad credentials", func(t *testing.T) {
		app := fiber.New()
		cfg := &config.Config{
			FirebaseEnabled: true,
			FirebaseCreds:   "/nonexistent/creds.json",
		}
		app.Get("/me", FirebaseAuth(cfg), func(c *fiber.Ctx) error {
			return c.SendStatus(http.StatusOK)
		})

		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("got status %d, want 503", resp.StatusCode)
		}
	})
}

func TestSetRolePermission_RuntimeUpdate(t *testing.T) {
	app := fiber.New()
	app.Use(func(c *fiber.Ctx) error {
		c.Locals("role", "cashier")
		return c.Next()
	})
	app.Get("/custom", RequirePermission("custom.perm"), func(c *fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	// Initially forbidden
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, "/custom", nil))
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d, want 403", resp.StatusCode)
	}

	// Grant dynamically
	SetRolePermission("cashier", "custom.perm", true)
	defer SetRolePermission("cashier", "custom.perm", false)

	resp, err = app.Test(httptest.NewRequest(http.MethodGet, "/custom", nil))
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d, want 200 after grant", resp.StatusCode)
	}
}
