package main

import (
	"context"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"
	_ "github.com/netpos/kasir-api/docs"
	"github.com/netpos/kasir-api/internal/ai"
	"github.com/netpos/kasir-api/internal/config"
	"github.com/netpos/kasir-api/internal/cron"
	"github.com/netpos/kasir-api/internal/db"
	"github.com/netpos/kasir-api/internal/handler"
	"github.com/netpos/kasir-api/internal/middleware"
	"github.com/netpos/kasir-api/internal/repository"
	"github.com/netpos/kasir-api/internal/worker"
	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
)

// @title           NetPOS API
// @version         1.0
// @description     Backend API untuk sistem NetPOS (Minimarket, Grosir, Hybrid)
// @host            localhost:8080
// @BasePath        /
// @securityDefinitions.apikey  BearerAuth
// @in              header
// @name            Authorization
// @description     Masukkan token dengan format: Bearer <firebase_id_token>
func main() {
	if loc, err := time.LoadLocation("Asia/Jakarta"); err == nil {
		time.Local = loc
	} else {
		time.Local = time.FixedZone("WIB", 7*3600)
	}
	log.Logger = log.Output(zerolog.ConsoleWriter{Out: os.Stderr, TimeFormat: time.RFC3339})

	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	pool, err := db.NewPool(ctx, cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("failed to connect to database")
	}
	defer pool.Close()

	app := fiber.New(fiber.Config{
		AppName:      "NetPOS API",
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		BodyLimit:    50 * 1024 * 1024,
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			msg := "terjadi kesalahan pada server"
			if e, ok := err.(*fiber.Error); ok {
				code = e.Code
				msg = e.Message
			} else {
				log.Error().Err(err).Str("path", c.Path()).Msg("unhandled fiber error")
			}
			return c.Status(code).JSON(fiber.Map{"error": msg})
		},
	})

	app.Use(recover.New())
	app.Use(func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "no-referrer")
		return c.Next()
	})
	allowedOrigins := os.Getenv("CORS_ALLOWED_ORIGINS")
	if allowedOrigins == "" {
		allowedOrigins = "*"
	}
	app.Use(cors.New(cors.Config{
		AllowOrigins: allowedOrigins,
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE, OPTIONS",
	}))
	app.Use(logger.New())
	if strings.EqualFold(os.Getenv("APP_ENV"), "development") {
		app.Use(func(c *fiber.Ctx) error {
			start := time.Now()
			reqBody := "[empty]"
			ct := string(c.Request().Header.ContentType())
			if strings.Contains(ct, "multipart/form-data") {
				reqBody = "[multipart/form-data]"
			} else if len(c.Body()) > 0 {
				reqBody = string(c.Body())
				if len(reqBody) > 2000 {
					reqBody = reqBody[:2000] + "...(truncated)"
				}
			}
			log.Info().
				Str("method", c.Method()).
				Str("path", c.OriginalURL()).
				Str("req_body", reqBody).
				Msg("HTTP Request")

			err := c.Next()

			respBody := string(c.Response().Body())
			if len(respBody) > 2000 {
				respBody = respBody[:2000] + "...(truncated)"
			}
			log.Info().
				Str("method", c.Method()).
				Str("path", c.OriginalURL()).
				Int("status", c.Response().StatusCode()).
				Dur("latency", time.Since(start)).
				Str("resp_body", respBody).
				Msg("HTTP Response")
			return err
		})
	}
	app.Use(middleware.RateLimit(120, time.Minute))
	app.Use(middleware.AuditLogWithPool(pool))
	app.Static("/uploads", "./uploads")

	healthHandler := handler.NewHealthHandler(pool)
	productRepo := repository.NewProductRepo(pool)
	productHandler := handler.NewProductHandler(productRepo)
	inventoryRepo := repository.NewInventoryRepo(pool)
	inventoryHandler := handler.NewInventoryHandler(inventoryRepo)
	customerRepo := repository.NewCustomerRepo(pool)
	customerHandler := handler.NewCustomerHandler(customerRepo)
	shiftRepo := repository.NewShiftRepo(pool)
	shiftHandler := handler.NewShiftHandler(shiftRepo)
	txRepo := repository.NewTransactionRepo(pool)
	txHandler := handler.NewTransactionHandler(txRepo)
	accountingHandler := handler.NewAccountingHandler(pool)
	authHandler := handler.NewAuthHandler(pool)
	transferHandler := handler.NewTransferHandler(pool)
	wholesaleHandler := handler.NewWholesaleHandler(pool)
	extraHandler := handler.NewExtraHandler(pool)
	poOpnameHandler := handler.NewPOOpnameHandler(pool)
	masterCatalogHandler := handler.NewMasterCatalogHandler(pool)
	masterOpsHandler := handler.NewMasterOpsHandler(pool)
	posExtraHandler := handler.NewPOSExtraHandler(pool)
	systemHandler := handler.NewSystemHandler(pool)
	supplyChainHandler := handler.NewSupplyChainHandler(pool)
	crmFinanceHandler := handler.NewCRMFinanceHandler(pool)

	scanner, err := ai.NewImageScanner(cfg.ONNXEnabled, cfg.ONNXModelPath)
	if err != nil {
		log.Warn().Err(err).Msg("onnx scanner disabled")
		scanner, _ = ai.NewImageScanner(false, "")
	}
	scanOCRHandler := handler.NewScanOCRHandler(pool, scanner)

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()
	go worker.NewJobWorker(pool).Start(workerCtx)
	go cron.StartScheduler(workerCtx, pool)

	app.Get("/health", healthHandler.Check)
	if !strings.EqualFold(cfg.AppEnv, "production") {
		app.Get("/swagger/*", swagger.HandlerDefault)
	}
	app.Get("/api/public/products", posExtraHandler.PublicProducts)
	app.Post("/api/auth/register", authHandler.Register)
	app.Post("/api/auth/forgot-password", authHandler.ForgotPassword)

	api := app.Group("/api", middleware.FirebaseAuthWithPool(cfg, pool))

	// Database Import / Export (.sql) - Admin/Owner only
	databaseHandler := handler.NewDatabaseHandler(cfg.DatabaseURL)
	api.Get("/database/export", middleware.RequirePermission("system.backup"), databaseHandler.ExportSQL)
	api.Post("/database/import", middleware.RequirePermission("system.backup"), databaseHandler.ImportSQL)

	// Products
	api.Get("/products", middleware.RequirePermission("product.view"), productHandler.List)
	api.Get("/products/labels/queue", middleware.RequirePermission("product.view"), masterCatalogHandler.GetLabelQueue)
	api.Post("/products/labels/mark-printed", middleware.RequirePermission("product.view"), masterCatalogHandler.MarkLabelsPrinted)
	api.Get("/products/export", middleware.RequirePermission("product.view"), productHandler.ExportProductsCSV)
	api.Post("/products/import", middleware.RequirePermission("product.create"), productHandler.ImportProductsCSV)
	api.Post("/products/scan-image", middleware.RequirePermission("product.view"), scanOCRHandler.ScanProductImage)
	api.Post("/products/:id/image", middleware.RequirePermission("product.update"), scanOCRHandler.UploadProductImage)
	api.Get("/products/barcode/:code", middleware.RequirePermission("product.view"), productHandler.GetByBarcode)
	api.Get("/products/:id", middleware.RequirePermission("product.view"), productHandler.GetByID)
	api.Post("/products", middleware.RequirePermission("product.create"), productHandler.Create)
	api.Put("/products/:id", middleware.RequirePermission("product.update"), productHandler.Update)
	api.Delete("/products/:id", middleware.RequirePermission("product.delete"), productHandler.Delete)

	// Inventory & Warehouses
	api.Get("/warehouses", middleware.RequirePermission("inventory.view"), inventoryHandler.ListWarehouses)
	api.Get("/inventory", middleware.RequirePermission("inventory.view"), inventoryHandler.ListInventory)
	api.Get("/stock-adjustment-reasons", middleware.RequirePermission("inventory.view"), inventoryHandler.ListAdjustmentReasons)
	api.Post("/inventory/adjust", middleware.RequirePermission("inventory.adjust"), inventoryHandler.AdjustStock)

	// Customers
	api.Get("/customers", middleware.RequirePermission("customer.view"), customerHandler.List)
	api.Post("/customers", middleware.RequirePermission("customer.create"), customerHandler.Create)

	// Shifts
	api.Get("/shifts/current", middleware.RequirePermission("shift.view"), shiftHandler.Current)
	api.Post("/shifts/open", middleware.RequirePermission("shift.open"), shiftHandler.Open)
	api.Post("/shifts/close", middleware.RequirePermission("shift.close"), shiftHandler.Close)
	api.Get("/shifts/cash-movements", middleware.RequirePermission("shift.view"), shiftHandler.ListCashMovements)
	api.Post("/shifts/cash-movement", middleware.RequirePermission("shift.open"), shiftHandler.CashMovement)

	// Transactions (POS Checkout)
	api.Get("/transactions", middleware.RequirePermission("transaction.view"), txHandler.List)
	api.Post("/transactions/hold", middleware.RequirePermission("transaction.create"), posExtraHandler.HoldTransaction)
	api.Get("/transactions/held", middleware.RequirePermission("transaction.view"), posExtraHandler.ListHeld)
	api.Delete("/transactions/held/:id", middleware.RequirePermission("transaction.create"), posExtraHandler.DeleteHeld)
	api.Get("/transactions/:id", middleware.RequirePermission("transaction.view"), txHandler.Get)
	api.Post("/transactions/checkout", middleware.RequirePermission("transaction.create"), txHandler.Checkout)
	api.Post("/transactions/:id/void", middleware.RequirePermission("transaction.void"), txHandler.Void)

	// Accounting & Reports
	api.Get("/accounting/coa", middleware.RequirePermission("accounting.view"), accountingHandler.ListCOA)
	api.Post("/accounting/coa", middleware.RequirePermission("accounting.manage"), accountingHandler.CreateCOA)
	api.Get("/accounting/journals", middleware.RequirePermission("accounting.view"), accountingHandler.ListJournals)
	api.Post("/accounting/journals", middleware.RequirePermission("accounting.manage"), accountingHandler.CreateJournal)
	api.Get("/reports/daily-sales", middleware.RequirePermission("report.view"), accountingHandler.DailySalesReport)
	api.Get("/reports/daily-sales/export", middleware.RequirePermission("report.view"), accountingHandler.ExportDailySalesCSV)
	api.Get("/reports/trial-balance", middleware.RequirePermission("report.view"), accountingHandler.TrialBalance)
	api.Get("/fiscal-periods", middleware.RequirePermission("accounting.view"), accountingHandler.ListFiscalPeriods)
	api.Post("/fiscal-periods/:id/close", middleware.RequirePermission("accounting.manage"), accountingHandler.CloseFiscalPeriod)
	api.Get("/expenses", middleware.RequirePermission("accounting.view"), extraHandler.ListExpenses)
	api.Post("/expenses", middleware.RequirePermission("accounting.create"), extraHandler.CreateExpense)
	api.Post("/expenses/ocr", middleware.RequirePermission("accounting.create"), scanOCRHandler.OCRExpenseReceipt)
	api.Post("/expenses/confirm", middleware.RequirePermission("accounting.create"), scanOCRHandler.ConfirmExpenseWithStock)

	// Purchasing & Opname
	api.Get("/opnames", middleware.RequirePermission("inventory.opname"), poOpnameHandler.ListOpnames)
	api.Post("/opnames", middleware.RequirePermission("inventory.opname"), poOpnameHandler.CreateOpname)
	api.Post("/opnames/:id/submit", middleware.RequirePermission("inventory.opname"), poOpnameHandler.SubmitOpname)
	api.Post("/opnames/:id/cancel", middleware.RequirePermission("inventory.opname"), poOpnameHandler.CancelOpname)
	api.Get("/purchase-orders", middleware.RequirePermission("inventory.view"), poOpnameHandler.ListPOs)
	api.Post("/purchase-orders", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.CreatePO)
	api.Post("/purchase-orders/from-low-stock", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.CreatePOFromLowStock)
	api.Post("/purchase-orders/:id/receive", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.ReceivePO)
	api.Post("/purchase-orders/:id/receive-partial", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.ReceivePOPartial)
	api.Post("/purchase-orders/:id/cancel", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.CancelPO)
	api.Get("/requisitions", middleware.RequirePermission("inventory.view"), poOpnameHandler.ListRequisitions)
	api.Post("/requisitions", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.CreateRequisition)
	api.Post("/requisitions/:id/convert-po", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.ConvertRequisitionToPO)

	// Auth
	api.Get("/auth/me", authHandler.Me)

	// Inventory Lanjutan
	api.Get("/inventory/low-stock", middleware.RequirePermission("inventory.view"), transferHandler.LowStock)
	api.Get("/transfers", middleware.RequirePermission("inventory.transfer"), transferHandler.ListTransfers)
	api.Post("/transfers", middleware.RequirePermission("inventory.transfer"), transferHandler.CreateTransfer)
	api.Post("/transfers/:id/send", middleware.RequirePermission("inventory.transfer"), transferHandler.SendTransfer)
	api.Post("/transfers/:id/receive", middleware.RequirePermission("inventory.transfer"), transferHandler.ReceiveTransfer)
	api.Get("/stock-movements", middleware.RequirePermission("inventory.view"), supplyChainHandler.ListStockMovements)

	// Wholesale (Grosir / Hybrid)
	api.Get("/sales-documents", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.view"), wholesaleHandler.ListSalesDocs)
	api.Post("/sales-documents", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.create"), supplyChainHandler.CreateSalesDoc)
	api.Get("/sales-documents/:id", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.view"), wholesaleHandler.GetSalesDoc)
	api.Post("/sales-documents/:id/status", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.create"), supplyChainHandler.UpdateSalesDocStatus)
	api.Get("/fulfillment", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.view"), wholesaleHandler.ListFulfillment)
	api.Post("/fulfillment/:id/pick", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.create"), supplyChainHandler.PickFulfillment)
	api.Post("/fulfillment/:id/handover", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.create"), supplyChainHandler.HandoverFulfillment)
	api.Get("/ar", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.view"), wholesaleHandler.ListAR)
	api.Post("/ar/:id/pay", middleware.RequireMode("grosir", "hybrid"), middleware.RequirePermission("wholesale.create"), supplyChainHandler.PayAR)
	api.Get("/ap", middleware.RequirePermission("accounting.view"), supplyChainHandler.ListAP)
	api.Post("/ap/:id/pay", middleware.RequirePermission("accounting.manage"), supplyChainHandler.PayAP)
	api.Get("/returns", middleware.RequirePermission("transaction.view"), supplyChainHandler.ListReturns)
	api.Post("/returns", middleware.RequirePermission("transaction.refund"), supplyChainHandler.CreateReturn)
	api.Get("/delivery-routes", middleware.RequirePermission("wholesale.view"), supplyChainHandler.ListDeliveryRoutes)
	api.Post("/delivery-routes", middleware.RequirePermission("wholesale.create"), supplyChainHandler.CreateDeliveryRoute)
	api.Patch("/delivery-routes/:id/status", middleware.RequirePermission("wholesale.create"), supplyChainHandler.UpdateDeliveryRouteStatus)
	api.Get("/delivery-routes/:id/stops", middleware.RequirePermission("wholesale.view"), supplyChainHandler.ListDeliveryStops)
	api.Patch("/delivery-stops/:id/status", middleware.RequirePermission("wholesale.create"), supplyChainHandler.UpdateDeliveryStopStatus)

	// Integrations
	api.Get("/wa/receipt/:id", extraHandler.WAReceipt)

	// Master Catalog
	api.Get("/categories", masterCatalogHandler.ListCategories)
	api.Post("/categories", middleware.RequirePermission("product.update"), masterCatalogHandler.CreateCategory)
	api.Put("/categories/:id", middleware.RequirePermission("product.update"), masterCatalogHandler.UpdateCategory)
	api.Delete("/categories/:id", middleware.RequirePermission("product.delete"), masterCatalogHandler.DeleteCategory)
	api.Get("/brands", masterCatalogHandler.ListBrands)
	api.Post("/brands", middleware.RequirePermission("product.update"), masterCatalogHandler.CreateBrand)
	api.Put("/brands/:id", middleware.RequirePermission("product.update"), masterCatalogHandler.UpdateBrand)
	api.Delete("/brands/:id", middleware.RequirePermission("product.delete"), masterCatalogHandler.DeleteBrand)
	api.Get("/units", masterCatalogHandler.ListUnits)
	api.Post("/units", middleware.RequirePermission("product.update"), masterCatalogHandler.CreateUnit)
	api.Put("/units/:id", middleware.RequirePermission("product.update"), masterCatalogHandler.UpdateUnit)
	api.Delete("/units/:id", middleware.RequirePermission("product.delete"), masterCatalogHandler.DeleteUnit)
	api.Get("/attributes", masterCatalogHandler.ListAttributes)
	api.Post("/attributes", middleware.RequirePermission("product.update"), masterCatalogHandler.CreateAttribute)
	api.Get("/products/:id/variants", masterCatalogHandler.ListVariants)
	api.Post("/products/:id/variants", middleware.RequirePermission("product.update"), masterCatalogHandler.CreateVariant)
	api.Delete("/variants/:id", middleware.RequirePermission("product.delete"), masterCatalogHandler.DeleteVariant)
	api.Get("/bundles", masterCatalogHandler.ListBundles)
	api.Post("/bundles", middleware.RequirePermission("product.update"), masterCatalogHandler.CreateBundle)
	api.Delete("/bundles/:id", middleware.RequirePermission("product.delete"), masterCatalogHandler.DeleteBundle)
	api.Get("/price-lists", masterCatalogHandler.ListPriceLists)
	api.Post("/price-lists", middleware.RequirePermission("product.update"), masterCatalogHandler.CreatePriceList)
	api.Delete("/price-lists/:id", middleware.RequirePermission("product.delete"), masterCatalogHandler.DeletePriceList)

	// Master Ops
	api.Get("/suppliers", masterOpsHandler.ListSuppliers)
	api.Post("/suppliers", middleware.RequirePermission("system.settings"), masterOpsHandler.CreateSupplier)
	api.Delete("/suppliers/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.DeleteSupplier)
	api.Get("/stores", masterOpsHandler.ListStores)
	api.Post("/stores", middleware.RequirePermission("system.settings"), masterOpsHandler.CreateStore)
	api.Put("/stores/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.UpdateStore)
	api.Delete("/stores/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.DeleteStore)
	api.Post("/warehouses", middleware.RequirePermission("system.settings"), masterOpsHandler.CreateWarehouse)
	api.Put("/warehouses/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.UpdateWarehouse)
	api.Delete("/warehouses/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.DeleteWarehouse)
	api.Get("/payment-methods", masterOpsHandler.ListPaymentMethods)
	api.Post("/payment-methods", middleware.RequirePermission("system.settings"), masterOpsHandler.CreatePaymentMethod)
	api.Put("/payment-methods/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.UpdatePaymentMethod)
	api.Delete("/payment-methods/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.DeletePaymentMethod)
	api.Get("/tax-rates", masterOpsHandler.ListTaxRates)
	api.Post("/tax-rates", middleware.RequirePermission("system.settings"), masterOpsHandler.CreateTaxRate)
	api.Put("/tax-rates/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.UpdateTaxRate)
	api.Delete("/tax-rates/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.DeleteTaxRate)
	api.Get("/expense-categories", masterOpsHandler.ListExpenseCategories)
	api.Get("/promotions", masterOpsHandler.ListPromotions)
	api.Post("/promotions", middleware.RequirePermission("system.settings"), masterOpsHandler.CreatePromotion)
	api.Put("/promotions/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.UpdatePromotion)
	api.Delete("/promotions/:id", middleware.RequirePermission("system.settings"), masterOpsHandler.DeletePromotion)
	api.Get("/users", middleware.RequirePermission("system.users"), masterOpsHandler.ListUsers)
	api.Post("/users", middleware.RequirePermission("system.users"), masterOpsHandler.CreateUser)
	api.Put("/users/:id", middleware.RequirePermission("system.users"), masterOpsHandler.UpdateUser)
	api.Delete("/users/:id", middleware.RequirePermission("system.users"), masterOpsHandler.DeleteUser)
	api.Get("/settings", masterOpsHandler.ListSettings)
	api.Put("/settings", middleware.RequirePermission("system.settings"), masterOpsHandler.UpdateSetting)

	// POS Extra
	api.Get("/gift-cards", posExtraHandler.ListGiftCards)
	api.Post("/gift-cards", middleware.RequirePermission("system.settings"), posExtraHandler.CreateGiftCard)
	api.Post("/gift-cards/:id/topup", middleware.RequirePermission("system.settings"), posExtraHandler.TopUpGiftCard)

	// System & Reports
	api.Get("/reports/profit-loss", middleware.RequirePermission("report.view"), systemHandler.ProfitLoss)
	api.Get("/reports/balance-sheet", middleware.RequirePermission("report.view"), crmFinanceHandler.BalanceSheet)
	api.Get("/reports/ar-ap-aging", middleware.RequirePermission("report.view"), accountingHandler.ARAPAgingReport)
	api.Get("/fixed-assets", middleware.RequirePermission("accounting.view"), systemHandler.ListFixedAssets)
	api.Post("/fixed-assets", middleware.RequirePermission("accounting.manage"), systemHandler.CreateFixedAsset)
	api.Put("/fixed-assets/:id", middleware.RequirePermission("accounting.manage"), systemHandler.UpdateFixedAsset)
	api.Delete("/fixed-assets/:id", middleware.RequirePermission("accounting.manage"), systemHandler.DeleteFixedAsset)
	api.Get("/bank-accounts", middleware.RequirePermission("accounting.view"), crmFinanceHandler.ListBankAccounts)
	api.Get("/bank-accounts/daily-report", middleware.RequirePermission("accounting.view"), crmFinanceHandler.BankDailyReport)
	api.Get("/bank-accounts/daily-report/:date", middleware.RequirePermission("accounting.view"), crmFinanceHandler.BankDailyBreakdown)
	api.Get("/analytics/sales", middleware.RequirePermission("report.view"), crmFinanceHandler.SalesAnalytics)
	api.Post("/promotions/apply", middleware.RequirePermission("transaction.create"), crmFinanceHandler.ApplyPromotion)
	api.Post("/bank-accounts", middleware.RequirePermission("accounting.manage"), crmFinanceHandler.CreateBankAccount)
	api.Post("/bank-accounts/transfer", middleware.RequirePermission("accounting.manage"), crmFinanceHandler.TransferBankBalance)
	api.Post("/bank-accounts/:id/balance", middleware.RequirePermission("accounting.manage"), crmFinanceHandler.RecordBankBalance)
	api.Put("/bank-accounts/:id", middleware.RequirePermission("accounting.manage"), crmFinanceHandler.UpdateBankAccount)
	api.Delete("/bank-accounts/:id", middleware.RequirePermission("accounting.manage"), crmFinanceHandler.DeleteBankAccount)
	api.Get("/daily-closings", middleware.RequirePermission("accounting.view"), crmFinanceHandler.ListDailyClosings)
	api.Post("/daily-closings", middleware.RequirePermission("accounting.manage"), crmFinanceHandler.CreateDailyClosing)
	api.Get("/wa-templates", crmFinanceHandler.ListWATemplates)
	api.Post("/wa-templates", middleware.RequirePermission("system.settings"), crmFinanceHandler.CreateWATemplate)
	api.Put("/wa-templates/:id", middleware.RequirePermission("system.settings"), crmFinanceHandler.UpdateWATemplate)
	api.Delete("/wa-templates/:id", middleware.RequirePermission("system.settings"), crmFinanceHandler.DeleteWATemplate)
	api.Get("/webhooks", middleware.RequirePermission("system.settings"), crmFinanceHandler.ListWebhooks)
	api.Post("/webhooks", middleware.RequirePermission("system.settings"), crmFinanceHandler.CreateWebhook)
	api.Post("/webhooks/test", middleware.RequirePermission("system.settings"), systemHandler.TestWebhook)
	api.Delete("/webhooks/:id", middleware.RequirePermission("system.settings"), crmFinanceHandler.DeleteWebhook)
	api.Put("/customers/:id", middleware.RequirePermission("customer.update"), crmFinanceHandler.UpdateCustomer)
	api.Delete("/customers/:id", middleware.RequirePermission("system.users"), crmFinanceHandler.DeleteCustomer)
	api.Get("/customers/:id/addresses", middleware.RequirePermission("customer.view"), crmFinanceHandler.ListCustomerAddresses)
	api.Get("/customers/:id/points", middleware.RequirePermission("customer.view"), crmFinanceHandler.GetCustomerPoints)
	api.Post("/customers/:id/points/redeem", middleware.RequirePermission("customer.update"), crmFinanceHandler.RedeemCustomerPoints)
	api.Get("/notifications", systemHandler.ListNotifications)
	api.Put("/notifications/read-all", systemHandler.MarkAllNotificationsRead)
	api.Put("/notifications/:id/read", systemHandler.MarkNotificationRead)
	api.Get("/audit-logs", middleware.RequirePermission("system.audit"), systemHandler.ListAuditLogs)
	api.Get("/feature-flags", middleware.RequirePermission("system.audit"), systemHandler.ListFeatureFlags)
	api.Get("/approvals/stock-adjustments", middleware.RequirePermission("inventory.view"), systemHandler.ListStockAdjustmentRequests)
	api.Post("/approvals/stock-adjustments/:id/approve", middleware.RequirePermission("inventory.adjust"), systemHandler.ApproveStockAdjustment)
	api.Post("/approvals/stock-adjustments/:id/reject", middleware.RequirePermission("inventory.adjust"), systemHandler.RejectStockAdjustment)
	api.Get("/approvals/price-changes", middleware.RequirePermission("product.view"), systemHandler.ListPriceChangeRequests)
	api.Post("/approvals/price-changes/:id/approve", middleware.RequirePermission("product.update"), systemHandler.ApprovePriceChange)
	api.Post("/approvals/price-changes/:id/reject", middleware.RequirePermission("product.update"), systemHandler.RejectPriceChange)
	api.Put("/feature-flags/:code", middleware.RequirePermission("system.settings"), systemHandler.ToggleFeatureFlag)
	api.Get("/rbac/permissions", middleware.RequirePermission("system.users"), systemHandler.ListRolePermissions)
	api.Put("/rbac/permissions", middleware.RequirePermission("system.users"), systemHandler.UpdateRolePermission)

	go func() {
		if err := app.Listen(":" + cfg.AppPort); err != nil {
			log.Fatal().Err(err).Msg("server error")
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Info().Msg("shutting down server...")
	_ = app.ShutdownWithTimeout(10 * time.Second)
}
