package handler

import (
	"net/mail"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/rs/zerolog/log"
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
	}
	if err := c.BodyParser(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format request tidak valid"})
	}

	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	if body.Name == "" || body.Email == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name dan email wajib diisi"})
	}
	if _, err := mail.ParseAddress(body.Email); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format email tidak valid"})
	}

	// Security: public registration always assigns least-privilege 'cashier' role
	const defaultRole = "cashier"
	var id int64
	err := h.pool.QueryRow(c.Context(), `
		INSERT INTO users (name, email, role, is_active)
		VALUES ($1, $2, $3, TRUE)
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name
		RETURNING id
	`, body.Name, body.Email, defaultRole).Scan(&id)
	if err != nil {
		log.Error().Err(err).Str("email", body.Email).Msg("register user failed")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "gagal mendaftarkan akun"})
	}
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{"id": id, "role": defaultRole})
}

func (h *AuthHandler) ForgotPassword(c *fiber.Ctx) error {
	var body struct {
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Email) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "email wajib diisi"})
	}
	email := strings.ToLower(strings.TrimSpace(body.Email))
	if _, err := mail.ParseAddress(email); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "format email tidak valid"})
	}

	var id int64
	_ = h.pool.QueryRow(c.Context(), `SELECT id FROM users WHERE email = $1 AND is_active = TRUE`, email).Scan(&id)

	// Security: always return 200 to prevent user enumeration
	return c.JSON(fiber.Map{
		"message": "Jika email terdaftar, link reset password akan dikirim ke email Anda",
	})
}
