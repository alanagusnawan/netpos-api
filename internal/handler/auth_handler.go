package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuthHandler struct {
	pool *pgxpool.Pool
}

func NewAuthHandler(pool *pgxpool.Pool) *AuthHandler {
	return &AuthHandler{pool: pool}
}

// Me godoc
// @Summary      Get Current User
// @Description  Mengambil profil user yang sedang login beserta role
// @Tags         Auth
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Failure      401  {object}  model.ErrorResponse
// @Security     BearerAuth
// @Router       /api/auth/me [get]
func (h *AuthHandler) Me(c *fiber.Ctx) error {
	userID, _ := c.Locals("user_id").(int64)
	role, _ := c.Locals("role").(string)

	var name, email string
	err := h.pool.QueryRow(c.Context(), `
		SELECT COALESCE(name, ''), COALESCE(email, '')
		FROM users
		WHERE id = $1
	`, userID).Scan(&name, &email)
	if err != nil {
		return c.JSON(fiber.Map{
			"user_id": userID,
			"role":    role,
		})
	}
	return c.JSON(fiber.Map{
		"user_id": userID,
		"name":    name,
		"email":   email,
		"role":    role,
	})
}

func (h *AuthHandler) Register(c *fiber.Ctx) error {
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(400).JSON(fiber.Map{"error": err.Error()})
	}
	if body.Name == "" || body.Email == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name dan email wajib diisi"})
	}
	if body.Role == "" {
		body.Role = "cashier"
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `
		INSERT INTO users (name, email, role, is_active)
		VALUES ($1, $2, $3, TRUE)
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, body.Name, body.Email, body.Role).Scan(&id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(201).JSON(fiber.Map{"id": id, "role": body.Role})
}

func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil || body.Email == "" {
		return c.Status(400).JSON(fiber.Map{"error": "email wajib diisi"})
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `SELECT id FROM users WHERE email = $1 AND is_active = TRUE`, body.Email).Scan(&id)
	if err != nil {
		return c.Status(404).JSON(fiber.Map{"error": "Email tidak ditemukan"})
	}
	return c.JSON(fiber.Map{"message": "Link reset password dikirim ke email Anda"})
}
