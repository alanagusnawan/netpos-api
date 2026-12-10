package handler

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/shopspring/decimal"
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Code == "" {
		_ = h.pool.QueryRow(c.Context(), `SELECT next_sequence('supplier')`).Scan(&body.Code)
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO suppliers (code, name, phone, email) VALUES ($1, $2, $3, $4) RETURNING id`, body.Code, body.Name, body.Phone, body.Email).Scan(&id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	rows, err := h.pool.Query(c.Context(), `SELECT id, COALESCE(phone,''), name, mode::text, is_active FROM stores ORDER BY id ASC`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Type == "" {
		body.Type = "warehouse"
	}
	var id int64
	err := h.pool.QueryRow(c.Context(), `INSERT INTO warehouses (code, name, type) VALUES ($1, $2, $3) RETURNING id`, body.Code, body.Name, body.Type).Scan(&id)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	rows, err := h.pool.Query(c.Context(), `SELECT id, COALESCE(name,''), COALESCE(email,''), role::text, is_active FROM users ORDER BY id DESC`)
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	defer rows.Close()
	type item struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Email    string `json:"email"`
		Role     string `json:"role"`
		IsActive bool   `json:"is_active"`
	}
	var out []item
	for rows.Next() {
		var it item
		if rows.Scan(&it.ID, &it.Name, &it.Email, &it.Role, &it.IsActive) == nil {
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	tag, err := h.pool.Exec(c.Context(), `
		UPDATE settings
		SET value = $2, description = COALESCE(NULLIF($3, ''), description)
		WHERE key = $1
	`, body.Key, body.Value, body.Description)
	if err == nil && tag.RowsAffected() == 0 {
		_, err = h.pool.Exec(c.Context(), `
			INSERT INTO settings (key, value, description)
			VALUES ($1, $2, $3)
		`, body.Key, body.Value, body.Description)
	}
	if err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdateStore(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Code string `json:"code"`
		Name string `json:"name"`
		Mode string `json:"mode"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Code == "" {
		return c.Status(400).JSON(fiber.Map{"error": "code and name are required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE stores SET code = $1, name = $2, mode = COALESCE(NULLIF($3, ''), mode), updated_at = NOW() WHERE id = $4
	`, body.Code, body.Name, body.Mode, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteStore(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE stores SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteWarehouse(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE warehouses SET is_active = FALSE, updated_at = NOW() WHERE id = $1`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeletePaymentMethod(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE payment_methods SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreateTaxRate(c *fiber.Ctx) error {
	var body struct {
		Name string  `json:"name"`
		Rate float64 `json:"rate"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO tax_rates (name, rate, is_active) VALUES ($1, $2, TRUE) RETURNING id
	`, body.Name, body.Rate).Scan(&id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdateTaxRate(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name string  `json:"name"`
		Rate float64 `json:"rate"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE tax_rates SET name = $1, rate = $2 WHERE id = $3
	`, body.Name, body.Rate, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteTaxRate(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE tax_rates SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreatePromotion(c *fiber.Ctx) error {
	var body struct {
		Name  string  `json:"name"`
		Type  string  `json:"type"`
		Value float64 `json:"value"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	if body.Type == "" {
		body.Type = "percentage"
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO promotions (name, type, value, is_active) VALUES ($1, $2, $3, TRUE) RETURNING id
	`, body.Name, body.Type, body.Value).Scan(&id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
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
	if err := c.BodyParser(&body); err != nil || body.Name == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name is required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE promotions SET name = $1, type = COALESCE(NULLIF($2, ''), type), value = $3 WHERE id = $4
	`, body.Name, body.Type, body.Value, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeletePromotion(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE promotions SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}

func (h *MasterOpsHandler) CreateUser(c *fiber.Ctx) error {
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Email == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name and email are required"})
	}
	if body.Role == "" {
		body.Role = "cashier"
	}
	var id int64
	if err := h.pool.QueryRow(c.Context(), `
		INSERT INTO users (name, email, role, password_hash, is_active)
		VALUES ($1, $2, $3, '$2a$10$placeholderhash', TRUE) RETURNING id
	`, body.Name, body.Email, body.Role).Scan(&id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.Status(201).JSON(fiber.Map{"id": id})
}

func (h *MasterOpsHandler) UpdateUser(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	var body struct {
		Name  string `json:"name"`
		Email string `json:"email"`
		Role  string `json:"role"`
	}
	if err := c.BodyParser(&body); err != nil || body.Name == "" || body.Email == "" {
		return c.Status(400).JSON(fiber.Map{"error": "name and email are required"})
	}
	if _, err := h.pool.Exec(c.Context(), `
		UPDATE users SET name = $1, email = $2, role = COALESCE(NULLIF($3, ''), role) WHERE id = $4
	`, body.Name, body.Email, body.Role, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "updated"})
}

func (h *MasterOpsHandler) DeleteUser(c *fiber.Ctx) error {
	id, _ := strconv.ParseInt(c.Params("id"), 10, 64)
	if _, err := h.pool.Exec(c.Context(), `UPDATE users SET is_active = FALSE WHERE id = $1`, id); err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(fiber.Map{"status": "deleted"})
}
