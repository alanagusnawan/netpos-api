package handler

import (
	"encoding/json"
	"errors"
	"net/mail"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
	"golang.org/x/crypto/bcrypt"
)

type MasterOpsHandler struct {
	pool *pgxpool.Pool
}

func NewMasterOpsHandler(pool *pgxpool.Pool) *MasterOpsHandler {
	return &MasterOpsHandler{pool: pool}
}

// ListSuppliers godoc
// @Summary      List Suppliers
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/suppliers [get]
func (h *MasterOpsHandler) ListSuppliers(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, code, name, COALESCE(phone,''), COALESCE(email,'') FROM suppliers WHERE is_active = TRUE ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID    int64  `json:"id"`
		Code  string `json:"code"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
		Email string `json:"email"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Code, &it.Name, &it.Phone, &it.Email) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateSupplier godoc
// @Summary      Create Supplier
// @Tags         Master Ops
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Supplier"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/suppliers [post]
func (h *MasterOpsHandler) CreateSupplier(c *fiber.Ctx) error {
	var body struct {
		Code  string `json:"code"`
		Name  string `json:"name"`
		Phone string `json:"phone"`
		Email string `json:"email"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Code == "" {
		_ = h.pool.QueryRow(c.Context(), `SELECT next_sequence('supplier')`).Scan(&body.Code)
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO suppliers (code, name, phone, email) VALUES ($1, $2, $3, $4) RETURNING id`, body.Code, body.Name, body.Phone, body.Email).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// ListStores godoc
// @Summary      List Stores
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/stores [get]
func (h *MasterOpsHandler) ListStores(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, COALESCE(code,''), name, mode::text, is_active FROM stores ORDER BY id ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		Mode     string `json:"mode"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Code, &it.Name, &it.Mode, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// CreateWarehouse godoc
// @Summary      Create Warehouse
// @Tags         Master Ops
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]interface{}  true  "Warehouse"
// @Success      201   {object}  model.IDResponse
// @Security     BearerAuth
// @Router       /api/warehouses [post]
func (h *MasterOpsHandler) CreateWarehouse(c *fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Type string `json:"type"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Type == "" {
		body.Type = "warehouse"
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO warehouses (code, name, type) VALUES ($1, $2, $3) RETURNING id`, body.Code, body.Name, body.Type).Scan(&id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

// ListPaymentMethods godoc
// @Summary      List Payment Methods
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/payment-methods [get]
func (h *MasterOpsHandler) ListPaymentMethods(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, code, name, category::text, is_active FROM payment_methods ORDER BY id ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Code     string `json:"code"`
		Name     string `json:"name"`
		Type     string `json:"type"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Code, &it.Name, &it.Type, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListTaxRates godoc
// @Summary      List Tax Rates
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/tax-rates [get]
func (h *MasterOpsHandler) ListTaxRates(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, rate, is_active FROM tax_rates ORDER BY id ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64           `json:"id"`
		Name     string          `json:"name"`
		Rate     decimal.Decimal `json:"rate"`
		IsActive bool            `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.Rate, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListExpenseCategories godoc
// @Summary      List Expense Categories
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/expense-categories [get]
func (h *MasterOpsHandler) ListExpenseCategories(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, is_active FROM expense_categories ORDER BY id ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListPromotions godoc
// @Summary      List Promotions
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/promotions [get]
func (h *MasterOpsHandler) ListPromotions(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT id, name, type::text, value, is_active FROM promotions ORDER BY id DESC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID            int64           `json:"id"`
		Name          string          `json:"name"`
		PromoType     string          `json:"promo_type"`
		DiscountValue decimal.Decimal `json:"discount_value"`
		IsActive      bool            `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.PromoType, &it.DiscountValue, &it.IsActive) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListUsers godoc
// @Summary      List Users
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/users [get]
func (h *MasterOpsHandler) ListUsers(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `
		SELECT id, COALESCE(name,''), COALESCE(email,''), COALESCE(phone,''), role::text, is_active, COALESCE(pin_code,'')
		FROM users
		ORDER BY id DESC
	`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Role     string `json:"role"`
		IsActive bool   `json:"is_active"`
		PinCode  string `json:"pin_code"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.Email, &it.Phone, &it.Role, &it.IsActive, &it.PinCode) == nil {
			out = append(out, it)
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// ListSettings godoc
// @Summary      List Settings
// @Tags         Master Ops
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /api/settings [get]
func (h *MasterOpsHandler) ListSettings(c *fiber.Ctx) error {
	rows, err := h.pool.Query(c.Context(), `SELECT key, value FROM settings ORDER BY key ASC`)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) == nil {
			out[k] = v
		}
	}
	return c.JSON(fiber.Map{"data": out})
}

// UpdateSetting godoc
// @Summary      Update Setting
// @Tags         Master Ops
// @Accept       json
// @Produce      json
// @Param        body  body      map[string]string  true  "Setting key-value"
// @Success      200   {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/settings [put]
func (h *MasterOpsHandler) UpdateSetting(c *fiber.Ctx) error {
	var body struct {
		Key         string `json:"key"`
		Value       string `json:"value"`
		Description string `json:"description"`
	}
	if err := c.BodyParser(&body); err != nil || body.Key == "" {
		return c.Status(400).JSON(fiber.Map{"error": "key is required"})
	}
	jsonVal := strings.TrimSpace(body.Value)
	if !json.Valid([]byte(jsonVal)) {
		b, _ := json.Marshal(body.Value)
		jsonVal = string(b)
	}
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE settings
		SET value = $2::jsonb, description = COALESCE(NULLIF($3, ''), description)
		WHERE key = $1
	`, body.Key, jsonVal, body.Description)
	if err == nil && tag.RowsAffected() == 0 {
		_, err = h.pool.Exec(c.Context(), `
			INSERT INTO settings (key, value, description)
			VALUES ($1, $2::jsonb, $3)
		`, body.Key, jsonVal, body.Description)
	}
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

// DeleteSupplier godoc
// @Summary      Delete Supplier
// @Tags         Master Ops
// @Produce      json
// @Param        id   path      int  true  "ID"
// @Success      200  {object}  model.StatusResponse
// @Security     BearerAuth
// @Router       /api/suppliers/{id} [delete]
func (h *MasterOpsHandler) DeleteSupplier(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	_, err := h.pool.Exec(c.Context(), `UPDATE suppliers SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id)
	if err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreateStore(c *fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Mode string `json:"mode"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Code == "" {
		return c.Status(400).JSON(fiber.Map{"error": "code and name are required"})
	}
	if body.Mode == "" {
		body.Mode = "hybrid"
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO stores (code, name, mode, is_active) VALUES ($1, $2, $3, TRUE) RETURNING id
	`, body.Code, body.Name, body.Mode).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdateStore(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid store id"})
	}
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Mode string `json:"mode"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Code == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "code and name are required"})
	}
	if body.Mode != "" && body.Mode != "minimarket" && body.Mode != "grosir" && body.Mode != "hybrid" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "mode must be minimarket, grosir, or hybrid"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE stores SET code = $1, name = $2, mode = COALESCE(NULLIF($3, '')::store_mode, mode), updated_at = NOW() WHERE id = $4
	`, body.Code, body.Name, body.Mode, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteStore(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE stores SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) UpdateWarehouse(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Code == "" {
		return c.Status(400).JSON(fiber.Map{"error": "code and name are required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE warehouses SET code = $1, name = $2, updated_at = NOW() WHERE id = $3
	`, body.Code, body.Name, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteWarehouse(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE warehouses SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreatePaymentMethod(c *fiber.Ctx) error {
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Code == "" {
		return c.Status(400).JSON(fiber.Map{"error": "code and name are required"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO payment_methods (code, name, is_active) VALUES ($1, $2, TRUE) RETURNING id
	`, body.Code, body.Name).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdatePaymentMethod(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Code == "" {
		return c.Status(400).JSON(fiber.Map{"error": "code and name are required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE payment_methods SET code = $1, name = $2 WHERE id = $3
	`, body.Code, body.Name, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeletePaymentMethod(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE payment_methods SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreateTaxRate(c *fiber.Ctx) error {
	var body struct {
		Name string  `json:"name"`
		Rate float64 `json:"rate"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Rate < 0 || body.Rate > 100 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "rate must be between 0 and 100"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO tax_rates (name, rate, is_active) VALUES ($1, $2, TRUE) RETURNING id
	`, body.Name, body.Rate).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdateTaxRate(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name string  `json:"name"`
		Rate float64 `json:"rate"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Rate < 0 || body.Rate > 100 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "rate must be between 0 and 100"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE tax_rates SET name = $1, rate = $2 WHERE id = $3
	`, body.Name, body.Rate, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteTaxRate(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE tax_rates SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreatePromotion(c *fiber.Ctx) error {
	var body struct {
		Name  string  `json:"name"`
		Type  string  `json:"type"`
		Value float64 `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Type == "" {
		body.Type = "percentage"
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO promotions (name, type, value, is_active) VALUES ($1, $2, $3, TRUE) RETURNING id
	`, body.Name, body.Type, body.Value).Scan(&id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdatePromotion(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name  string  `json:"name"`
		Type  string  `json:"type"`
		Value float64 `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name is required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE promotions SET name = $1, type = COALESCE(NULLIF($2, '')::discount_type, type), value = $3 WHERE id = $4
	`, body.Name, body.Type, body.Value, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeletePromotion(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE promotions SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func normalizeUserRole(raw string) (string, bool) {
	role := strings.ToLower(strings.TrimSpace(raw))
	switch role {
	case "", "cashier":
		return "kasir", true
	case "warehouse":
		return "gudang", true
	case "admin", "owner", "manager", "kasir", "gudang":
		return role, true
	default:
		return "", false
	}
}

func (h *MasterOpsHandler) CreateUser(c *fiber.Ctx) error {
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Role     string `json:"role"`
		Password string `json:"password"`
		PinCode  string `json:"pin_code"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Email) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name and email are required"})
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	if _, err := mail.ParseAddress(body.Email); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid email format"})
	}
	role, ok := normalizeUserRole(body.Role)
	if !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid role"})
	}
	var passwordHash *string
	if pw := strings.TrimSpace(body.Password); pw != "" {
		if len(pw) < 6 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "password minimal 6 karakter"})
		}
		hashed, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		s := string(hashed)
		passwordHash = &s
	}
	isActive := true
	if body.IsActive != nil {
		isActive = *body.IsActive
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO users (firebase_uid, name, email, phone, role, password_hash, pin_code, is_active)
		VALUES ('pending_' || $2, $1, $2, NULLIF($3, ''), $4::user_role, $5, NULLIF($6, ''), $7)
		RETURNING id
	`, body.Name, body.Email, strings.TrimSpace(body.Phone), role, passwordHash, strings.TrimSpace(body.PinCode), isActive).Scan(&id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "email sudah terdaftar"})
		}
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdateUser(c *fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid user id"})
	}
	var body struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		Role     string `json:"role"`
		Password string `json:"password"`
		PinCode  string `json:"pin_code"`
		IsActive *bool  `json:"is_active"`
	}
	if err := c.BodyParser(&body); err != nil || strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.Email) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "name and email are required"})
	}
	body.Name = strings.TrimSpace(body.Name)
	body.Email = strings.ToLower(strings.TrimSpace(body.Email))
	if _, err := mail.ParseAddress(body.Email); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid email format"})
	}
	var roleParam string
	if strings.TrimSpace(body.Role) != "" {
		r, ok := normalizeUserRole(body.Role)
		if !ok {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid role"})
		}
		roleParam = r
	}
	var passwordHash *string
	if pw := strings.TrimSpace(body.Password); pw != "" {
		if len(pw) < 6 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "password minimal 6 karakter"})
		}
		hashed, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
		if err != nil {
			return internalError(c, "terjadi kesalahan pada server", err)
		}
		s := string(hashed)
		passwordHash = &s
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE users
		SET name = $1,
		    email = $2,
		    phone = COALESCE(NULLIF($3, ''), phone),
		    role = COALESCE(NULLIF($4, '')::user_role, role),
		    password_hash = COALESCE($5, password_hash),
		    pin_code = COALESCE(NULLIF($6, ''), pin_code),
		    is_active = COALESCE($7, is_active),
		    updated_at = NOW()
		WHERE id = $8
	`, body.Name, body.Email, strings.TrimSpace(body.Phone), roleParam, passwordHash, strings.TrimSpace(body.PinCode), body.IsActive, id); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "email sudah terdaftar"})
		}
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteUser(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE users SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return internalError(c, "terjadi kesalahan pada server", err)
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}
