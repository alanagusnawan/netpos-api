package handler

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v2"
)

func TestDatabaseHandler_Validation(t *testing.T) {
	t.Run("export fails when dbURL is empty", func(t *testing.T) {
		app := fiber.New()
		h := NewDatabaseHandler("")
		app.Get("/export", h.ExportSQL)

		req := httptest.NewRequest(http.MethodGet, "/export", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusInternalServerError {
			t.Fatalf("got %d, want 500", resp.StatusCode)
		}
	})

	t.Run("import rejects non-sql extension", func(t *testing.T) {
		app := fiber.New()
		h := NewDatabaseHandler("postgres://localhost/test")
		app.Post("/import", h.ImportSQL)

		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		fw, _ := w.CreateFormFile("file", "evil.exe")
		_, _ = fw.Write([]byte("SELECT 1;"))
		_ = w.Close()

		req := httptest.NewRequest(http.MethodPost, "/import", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestAuthHandler_InputValidation(t *testing.T) {
	h := NewAuthHandler(nil)

	t.Run("register rejects invalid email", func(t *testing.T) {
		app := fiber.New()
		app.Post("/register", h.Register)

		req := httptest.NewRequest(http.MethodPost, "/register", bytes.NewBufferString(`{"name":"Test","email":"not-an-email"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("forgot password rejects empty email", func(t *testing.T) {
		app := fiber.New()
		app.Post("/forgot", h.ForgotPassword)

		req := httptest.NewRequest(http.MethodPost, "/forgot", bytes.NewBufferString(`{"email":""}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestScanOCRHandler_RejectsInvalidImageUpload(t *testing.T) {
	app := fiber.New()
	h := NewScanOCRHandler(nil, nil)
	app.Post("/products/:id/image", h.UploadProductImage)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("image", "xss.html")
	_, _ = fw.Write([]byte("<html><script>alert(1)</script></html>"))
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/products/1/image", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", resp.StatusCode)
	}
}

func TestScanOCRHandler_OCRExpenseRejectsNonImage(t *testing.T) {
	app := fiber.New()
	h := NewScanOCRHandler(nil, nil)
	app.Post("/expenses/ocr", h.OCRExpenseReceipt)

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, _ := w.CreateFormFile("image", "script.sh")
	_, _ = fw.Write([]byte("#!/bin/sh\necho hi\n"))
	_ = w.Close()

	req := httptest.NewRequest(http.MethodPost, "/expenses/ocr", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", resp.StatusCode)
	}
}

func TestPOSExtraHandler_DeleteHeldRejectsInvalidID(t *testing.T) {
	app := fiber.New()
	h := NewPOSExtraHandler(nil)
	app.Delete("/transactions/held/:id", h.DeleteHeld)

	req := httptest.NewRequest(http.MethodDelete, "/transactions/held/abc", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", resp.StatusCode)
	}
}

func TestTransferHandler_CreateValidation(t *testing.T) {
	h := NewTransferHandler(nil)
	app := fiber.New()
	app.Post("/transfers", h.CreateTransfer)

	t.Run("rejects same source and destination warehouse", func(t *testing.T) {
		body := `{"from_warehouse_id":1,"to_warehouse_id":1,"items":[{"product_id":1,"qty":2}]}`
		req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("rejects empty items", func(t *testing.T) {
		body := `{"from_warehouse_id":1,"to_warehouse_id":2,"items":[]}`
		req := httptest.NewRequest(http.MethodPost, "/transfers", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestSupplyChainHandler_PayARValidation(t *testing.T) {
	h := NewSupplyChainHandler(nil)
	app := fiber.New()
	app.Post("/ar/:id/pay", h.PayAR)

	req := httptest.NewRequest(http.MethodPost, "/ar/abc/pay", bytes.NewBufferString(`{"amount":"10000"}`))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", resp.StatusCode)
	}
}

func TestPOOpnameHandler_CreatePOValidation(t *testing.T) {
	h := NewPOOpnameHandler(nil)
	app := fiber.New()
	app.Post("/purchase-orders", h.CreatePO)

	t.Run("rejects missing supplier", func(t *testing.T) {
		body := `{"supplier_id":0,"items":[{"product_id":1,"qty":2,"unit_cost":"1000"}]}`
		req := httptest.NewRequest(http.MethodPost, "/purchase-orders", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("rejects negative unit cost", func(t *testing.T) {
		body := `{"supplier_id":1,"items":[{"product_id":1,"qty":2,"unit_cost":"-100"}]}`
		req := httptest.NewRequest(http.MethodPost, "/purchase-orders", bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestParsePagination(t *testing.T) {
	app := fiber.New()
	app.Get("/items", func(c *fiber.Ctx) error {
		limit, offset := parsePagination(c, 20, 100)
		return c.JSON(fiber.Map{"limit": limit, "offset": offset})
	})

	req := httptest.NewRequest(http.MethodGet, "/items?limit=9999&offset=-5", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("got %d, want 200", resp.StatusCode)
	}
}

func TestCRMFinanceHandler_Validation(t *testing.T) {
	h := NewCRMFinanceHandler(nil)
	app := fiber.New()
	app.Post("/bank-accounts/:id/balance", h.RecordBankBalance)
	app.Post("/promotions/apply", h.ApplyPromotion)

	t.Run("rejects negative bank balance", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/bank-accounts/1/balance", bytes.NewBufferString(`{"balance":"-500"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("rejects empty promo code", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/promotions/apply", bytes.NewBufferString(`{"code":"","total":"10000"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestMasterOpsHandler_Validation(t *testing.T) {
	h := NewMasterOpsHandler(nil)
	app := fiber.New()
	app.Post("/tax-rates", h.CreateTaxRate)
	app.Post("/users", h.CreateUser)

	t.Run("rejects invalid tax rate", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/tax-rates", bytes.NewBufferString(`{"name":"PPN","rate":150}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("rejects invalid user role", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/users", bytes.NewBufferString(`{"name":"Budi","email":"budi@example.com","role":"superhacker"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestMasterCatalogHandler_InvalidID(t *testing.T) {
	h := NewMasterCatalogHandler(nil)
	app := fiber.New()
	app.Put("/categories/:id", h.UpdateCategory)
	app.Delete("/brands/:id", h.DeleteBrand)

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodPut, "/categories/abc"},
		{http.MethodDelete, "/brands/0"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s %s got %d, want 400", tc.method, tc.path, resp.StatusCode)
		}
	}
}

func TestP0_EndpointsValidation(t *testing.T) {
	app := fiber.New()
	sc := NewSupplyChainHandler(nil)
	crm := NewCRMFinanceHandler(nil)
	sys := NewSystemHandler(nil)

	app.Post("/returns", sc.CreateReturn)
	app.Post("/daily-closings", crm.CreateDailyClosing)
	app.Put("/notifications/:id/read", sys.MarkNotificationRead)

	t.Run("CreateReturn rejects empty items", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/returns", bytes.NewBufferString(`{"transaction_id":1,"items":[]}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("CreateDailyClosing rejects negative cash", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/daily-closings", bytes.NewBufferString(`{"actual_cash":"-100"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("MarkNotificationRead rejects invalid id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/notifications/abc/read", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestP1_EndpointsValidation(t *testing.T) {
	app := fiber.New()
	sc := NewSupplyChainHandler(nil)
	pos := NewPOSExtraHandler(nil)
	sys := NewSystemHandler(nil)

	app.Post("/ap/:id/pay", sc.PayAP)
	app.Post("/gift-cards", pos.CreateGiftCard)
	app.Post("/gift-cards/:id/topup", pos.TopUpGiftCard)
	app.Put("/feature-flags/:code", sys.ToggleFeatureFlag)

	t.Run("PayAP rejects invalid PO id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/ap/abc/pay", bytes.NewBufferString(`{"amount":"5000"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("CreateGiftCard rejects zero balance", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/gift-cards", bytes.NewBufferString(`{"code":"GC-01","initial_balance":"0"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("TopUpGiftCard rejects negative amount", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/gift-cards/1/topup", bytes.NewBufferString(`{"amount":"-100"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("ToggleFeatureFlag rejects empty payload", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/feature-flags/ai_scanner", bytes.NewBufferString(`{}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestP2_EndpointsValidation(t *testing.T) {
	app := fiber.New()
	crm := NewCRMFinanceHandler(nil)
	sys := NewSystemHandler(nil)

	app.Post("/webhooks", crm.CreateWebhook)
	app.Delete("/webhooks/:id", crm.DeleteWebhook)
	app.Post("/approvals/stock-adjustments/:id/approve", sys.ApproveStockAdjustment)
	app.Post("/approvals/stock-adjustments/:id/reject", sys.RejectStockAdjustment)

	t.Run("CreateWebhook rejects invalid URL", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/webhooks", bytes.NewBufferString(`{"url":"ftp://invalid"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("DeleteWebhook rejects invalid id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodDelete, "/webhooks/abc", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("ApproveStockAdjustment rejects invalid id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/approvals/stock-adjustments/0/approve", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("RejectStockAdjustment rejects invalid id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/approvals/stock-adjustments/xyz/reject", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestP3_EndpointsValidation(t *testing.T) {
	app := fiber.New()
	acc := NewAccountingHandler(nil)
	sc := NewSupplyChainHandler(nil)

	app.Post("/fiscal-periods/:id/close", acc.CloseFiscalPeriod)
	app.Post("/delivery-routes", sc.CreateDeliveryRoute)
	app.Patch("/delivery-routes/:id/status", sc.UpdateDeliveryRouteStatus)

	t.Run("CloseFiscalPeriod rejects invalid id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/fiscal-periods/abc/close", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("CreateDeliveryRoute rejects empty transaction_ids", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/delivery-routes", bytes.NewBufferString(`{"transaction_ids":[]}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("UpdateDeliveryRouteStatus rejects invalid status", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPatch, "/delivery-routes/1/status", bytes.NewBufferString(`{"status":"flying"}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestAllPhases_Validation(t *testing.T) {
	app := fiber.New()
	cat := NewMasterCatalogHandler(nil)
	crm := NewCRMFinanceHandler(nil)
	sh := NewShiftHandler(nil)
	acc := NewAccountingHandler(nil)
	sc := NewSupplyChainHandler(nil)
	po := NewPOOpnameHandler(nil)
	sys := NewSystemHandler(nil)

	app.Post("/products/:id/variants", cat.CreateVariant)
	app.Post("/bundles", cat.CreateBundle)
	app.Post("/wa-templates", crm.CreateWATemplate)
	app.Post("/shifts/cash-movement", sh.CashMovement)
	app.Post("/accounting/journals", acc.CreateJournal)
	app.Patch("/delivery-stops/:id/status", sc.UpdateDeliveryStopStatus)
	app.Post("/purchase-orders/:id/cancel", po.CancelPO)
	app.Post("/requisitions", po.CreateRequisition)
	app.Post("/approvals/price-changes/:id/approve", sys.ApprovePriceChange)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"CreateVariant empty name", http.MethodPost, "/products/1/variants", `{"name":""}`},
		{"CreateBundle empty items", http.MethodPost, "/bundles", `{"bundle_product_id":1,"items":[]}`},
		{"CreateWATemplate invalid category", http.MethodPost, "/wa-templates", `{"code":"c1","name":"n1","category":"bad","message_template":"hi"}`},
		{"CashMovement invalid type", http.MethodPost, "/shifts/cash-movement", `{"type":"other","amount":"100"}`},
		{"CreateJournal unbalanced", http.MethodPost, "/accounting/journals", `{"lines":[{"account_id":1,"debit":"100","credit":"0"},{"account_id":2,"debit":"0","credit":"50"}]}`},
		{"UpdateDeliveryStopStatus invalid status", http.MethodPatch, "/delivery-stops/1/status", `{"status":"lost"}`},
		{"CancelPO invalid id", http.MethodPost, "/purchase-orders/abc/cancel", ``},
		{"CreateRequisition empty items", http.MethodPost, "/requisitions", `{"items":[]}`},
		{"ApprovePriceChange invalid id", http.MethodPost, "/approvals/price-changes/0/approve", ``},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test error: %v", err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("got %d, want 400", resp.StatusCode)
			}
		})
	}
}

func TestFinalPhase_Validation(t *testing.T) {
	app := fiber.New()
	po := NewPOOpnameHandler(nil)
	crm := NewCRMFinanceHandler(nil)

	app.Post("/requisitions/:id/convert-po", po.ConvertRequisitionToPO)
	app.Post("/purchase-orders/:id/receive-partial", po.ReceivePOPartial)
	app.Get("/customers/:id/points", crm.GetCustomerPoints)
	app.Post("/customers/:id/points/redeem", crm.RedeemCustomerPoints)

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"ConvertRequisitionToPO missing supplier", http.MethodPost, "/requisitions/1/convert-po", `{"supplier_id":0}`},
		{"ReceivePOPartial empty items", http.MethodPost, "/purchase-orders/1/receive-partial", `{"items":[]}`},
		{"GetCustomerPoints invalid id", http.MethodGet, "/customers/abc/points", ``},
		{"RedeemCustomerPoints zero points", http.MethodPost, "/customers/1/points/redeem", `{"points":0}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test error: %v", err)
			}
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("got %d, want 400", resp.StatusCode)
			}
		})
	}
}

func TestAuthRBACAndCatalogCSV_Validation(t *testing.T) {
	app := fiber.New()
	sys := NewSystemHandler(nil)
	prod := NewProductHandler(nil)

	app.Put("/rbac/permissions", sys.UpdateRolePermission)
	app.Post("/products/import", prod.ImportProductsCSV)

	t.Run("UpdateRolePermission rejects invalid role", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPut, "/rbac/permissions", bytes.NewBufferString(`{"role":"hacker","permission":"product.view","allowed":true}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("ImportProductsCSV rejects non-csv file", func(t *testing.T) {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		fw, _ := w.CreateFormFile("file", "products.txt")
		_, _ = fw.Write([]byte("sku,name,price\nA1,Item,1000\n"))
		_ = w.Close()

		req := httptest.NewRequest(http.MethodPost, "/products/import", &buf)
		req.Header.Set("Content-Type", w.FormDataContentType())
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestPOSShiftAndInventory_Validation(t *testing.T) {
	app := fiber.New()
	po := NewPOOpnameHandler(nil)

	app.Post("/purchase-orders/from-low-stock", po.CreatePOFromLowStock)
	app.Post("/opnames/:id/cancel", po.CancelOpname)

	t.Run("CreatePOFromLowStock rejects missing supplier", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/purchase-orders/from-low-stock", bytes.NewBufferString(`{"supplier_id":0}`))
		req.Header.Set("Content-Type", "application/json")
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})

	t.Run("CancelOpname rejects invalid id", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/opnames/abc/cancel", nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test error: %v", err)
		}
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", resp.StatusCode)
		}
	})
}

func TestWholesaleAccountingSystem100_Validation(t *testing.T) {
	app := fiber.New()
	sc := NewSupplyChainHandler(nil)
	app.Get("/delivery-routes/:id/stops", sc.ListDeliveryStops)

	req := httptest.NewRequest(http.MethodGet, "/delivery-routes/abc/stops", nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test error: %v", err)
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("got %d, want 400", resp.StatusCode)
	}
}
