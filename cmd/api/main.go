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

// @title           KASIR POS API
// @version         1.0
// @description     Backend API untuk sistem KASIR POS (Minimarket, Grosir, Hybrid)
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
		AppName:      "KASIR POS API",
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	})

	app.Use(recover.New())
	app.Use(cors.New())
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
	app.Use(middleware.AuditLog())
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
	app.Get("/swagger/*", swagger.HandlerDefault)
	app.Get("/api/public/products", posExtraHandler.PublicProducts)
	app.Post("/api/auth/register", authHandler.Register)
	app.Post("/api/auth/forgot-password", authHandler.ForgotPassword)

	api := app.Group("/api", middleware.FirebaseAuth(cfg))

	// Products
	api.Get("/products", middleware.RequirePermission("product.view"), productHandler.List)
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
	api.Get("/shifts/current", shiftHandler.Current)
	api.Post("/shifts/open", shiftHandler.Open)
	api.Post("/shifts/close", shiftHandler.Close)

	// Transactions (POS Checkout)
	api.Get("/transactions", middleware.RequirePermission("transaction.view"), txHandler.List)
	api.Post("/transactions/hold", posExtraHandler.HoldTransaction)
	api.Get("/transactions/held", posExtraHandler.ListHeld)
	api.Get("/transactions/:id", middleware.RequirePermission("transaction.view"), txHandler.Get)
	api.Post("/transactions/checkout", middleware.RequirePermission("transaction.create"), txHandler.Checkout)
	api.Post("/transactions/:id/void", middleware.RequirePermission("transaction.void"), txHandler.Void)

	// Accounting & Reports
	api.Get("/accounting/coa", middleware.RequirePermission("accounting.view"), accountingHandler.ListCOA)
	api.Get("/accounting/journals", middleware.RequirePermission("accounting.view"), accountingHandler.ListJournals)
	api.Get("/reports/daily-sales", middleware.RequirePermission("report.view"), accountingHandler.DailySalesReport)
	api.Get("/reports/trial-balance", middleware.RequirePermission("report.view"), accountingHandler.TrialBalance)
	api.Get("/expenses", middleware.RequirePermission("accounting.view"), extraHandler.ListExpenses)
	api.Post("/expenses", middleware.RequirePermission("accounting.create"), extraHandler.CreateExpense)
	api.Post("/expenses/ocr", middleware.RequirePermission("accounting.create"), scanOCRHandler.OCRExpenseReceipt)
	api.Post("/expenses/confirm", middleware.RequirePermission("accounting.create"), scanOCRHandler.ConfirmExpenseWithStock)

	// Purchasing & Opname
	api.Get("/opnames", middleware.RequirePermission("inventory.opname"), poOpnameHandler.ListOpnames)
	api.Post("/opnames", middleware.RequirePermission("inventory.opname"), poOpnameHandler.CreateOpname)
	api.Post("/opnames/:id/submit", middleware.RequirePermission("inventory.opname"), poOpnameHandler.SubmitOpname)
	api.Get("/purchase-orders", middleware.RequirePermission("inventory.view"), poOpnameHandler.ListPOs)
	api.Post("/purchase-orders", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.CreatePO)
	api.Post("/purchase-orders/:id/receive", middleware.RequirePermission("inventory.adjust"), poOpnameHandler.ReceivePO)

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
	api.Get("/sales-documents", middleware.RequireMode("grosir", "hybrid"), wholesaleHandler.ListSalesDocs)
	api.Post("/sales-documents", middleware.RequireMode("grosir", "hybrid"), supplyChainHandler.CreateSalesDoc)
	api.Get("/sales-documents/:id", middleware.RequireMode("grosir", "hybrid"), wholesaleHandler.GetSalesDoc)
	api.Post("/sales-documents/:id/status", middleware.RequireMode("grosir", "hybrid"), supplyChainHandler.UpdateSalesDocStatus)
	api.Get("/fulfillment", middleware.RequireMode("grosir", "hybrid"), wholesaleHandler.ListFulfillment)
	api.Post("/fulfillment/:id/pick", middleware.RequireMode("grosir", "hybrid"), supplyChainHandler.PickFulfillment)
	api.Post("/fulfillment/:id/handover", middleware.RequireMode("grosir", "hybrid"), supplyChainHandler.HandoverFulfillment)
	api.Get("/ar", middleware.RequireMode("grosir", "hybrid"), wholesaleHandler.ListAR)
	api.Post("/ar/:id/pay", middleware.RequireMode("grosir", "hybrid"), supplyChainHandler.PayAR)
	api.Get("/returns", supplyChainHandler.ListReturns)
	api.Get("/delivery-routes", supplyChainHandler.ListDeliveryRoutes)

	// Integrations
	api.Get("/wa/receipt/:id", extraHandler.WAReceipt)

	// Master Catalog
	api.Get("/categories", masterCatalogHandler.ListCategories)
	api.Post("/categories", masterCatalogHandler.CreateCategory)
	api.Put("/categories/:id", masterCatalogHandler.UpdateCategory)
	api.Delete("/categories/:id", masterCatalogHandler.DeleteCategory)
	api.Get("/brands", masterCatalogHandler.ListBrands)
	api.Post("/brands", masterCatalogHandler.CreateBrand)
	api.Put("/brands/:id", masterCatalogHandler.UpdateBrand)
	api.Delete("/brands/:id", masterCatalogHandler.DeleteBrand)
	api.Get("/units", masterCatalogHandler.ListUnits)
	api.Post("/units", masterCatalogHandler.CreateUnit)
	api.Put("/units/:id", masterCatalogHandler.UpdateUnit)
	api.Delete("/units/:id", masterCatalogHandler.DeleteUnit)
	api.Get("/attributes", masterCatalogHandler.ListAttributes)
	api.Post("/attributes", masterCatalogHandler.CreateAttribute)
	api.Get("/products/:id/variants", masterCatalogHandler.ListVariants)
	api.Get("/bundles", masterCatalogHandler.ListBundles)
	api.Get("/price-lists", masterCatalogHandler.ListPriceLists)

	// Master Ops
	api.Get("/suppliers", masterOpsHandler.ListSuppliers)
	api.Post("/suppliers", masterOpsHandler.CreateSupplier)
	api.Delete("/suppliers/:id", masterOpsHandler.DeleteSupplier)
	api.Get("/stores", masterOpsHandler.ListStores)
	api.Post("/stores", masterOpsHandler.CreateStore)
	api.Put("/stores/:id", masterOpsHandler.UpdateStore)
	api.Delete("/stores/:id", masterOpsHandler.DeleteStore)
	api.Post("/warehouses", masterOpsHandler.CreateWarehouse)
	api.Put("/warehouses/:id", masterOpsHandler.UpdateWarehouse)
	api.Delete("/warehouses/:id", masterOpsHandler.DeleteWarehouse)
	api.Get("/payment-methods", masterOpsHandler.ListPaymentMethods)
	api.Post("/payment-methods", masterOpsHandler.CreatePaymentMethod)
	api.Put("/payment-methods/:id", masterOpsHandler.UpdatePaymentMethod)
	api.Delete("/payment-methods/:id", masterOpsHandler.DeletePaymentMethod)
	api.Get("/tax-rates", masterOpsHandler.ListTaxRates)
	api.Post("/tax-rates", masterOpsHandler.CreateTaxRate)
	api.Put("/tax-rates/:id", masterOpsHandler.UpdateTaxRate)
	api.Delete("/tax-rates/:id", masterOpsHandler.DeleteTaxRate)
	api.Get("/expense-categories", masterOpsHandler.ListExpenseCategories)
	api.Get("/promotions", masterOpsHandler.ListPromotions)
	api.Post("/promotions", masterOpsHandler.CreatePromotion)
	api.Put("/promotions/:id", masterOpsHandler.UpdatePromotion)
	api.Delete("/promotions/:id", masterOpsHandler.DeletePromotion)
	api.Get("/users", masterOpsHandler.ListUsers)
	api.Post("/users", masterOpsHandler.CreateUser)
	api.Put("/users/:id", masterOpsHandler.UpdateUser)
	api.Delete("/users/:id", masterOpsHandler.DeleteUser)
	api.Get("/settings", masterOpsHandler.ListSettings)
	api.Put("/settings", masterOpsHandler.UpdateSetting)

	// POS Extra
	api.Get("/gift-cards", posExtraHandler.ListGiftCards)

	// System & Reports
	api.Get("/reports/profit-loss", systemHandler.ProfitLoss)
	api.Get("/reports/balance-sheet", crmFinanceHandler.BalanceSheet)
	api.Get("/fixed-assets", systemHandler.ListFixedAssets)
	api.Post("/fixed-assets", systemHandler.CreateFixedAsset)
	api.Put("/fixed-assets/:id", systemHandler.UpdateFixedAsset)
	api.Delete("/fixed-assets/:id", systemHandler.DeleteFixedAsset)
	api.Get("/bank-accounts", crmFinanceHandler.ListBankAccounts)
	api.Get("/bank-accounts/daily-report", crmFinanceHandler.BankDailyReport)
	api.Get("/bank-accounts/daily-report/:date", crmFinanceHandler.BankDailyBreakdown)
	api.Get("/analytics/sales", crmFinanceHandler.SalesAnalytics)
	api.Post("/promotions/apply", crmFinanceHandler.ApplyPromotion)
	api.Post("/bank-accounts", crmFinanceHandler.CreateBankAccount)
	api.Post("/bank-accounts/transfer", crmFinanceHandler.TransferBankBalance)
	api.Post("/bank-accounts/:id/balance", crmFinanceHandler.RecordBankBalance)
	api.Put("/bank-accounts/:id", crmFinanceHandler.UpdateBankAccount)
	api.Delete("/bank-accounts/:id", crmFinanceHandler.DeleteBankAccount)
	api.Get("/daily-closings", crmFinanceHandler.ListDailyClosings)
	api.Get("/wa-templates", crmFinanceHandler.ListWATemplates)
	api.Get("/webhooks", crmFinanceHandler.ListWebhooks)
	api.Put("/customers/:id", crmFinanceHandler.UpdateCustomer)
	api.Delete("/customers/:id", crmFinanceHandler.DeleteCustomer)
	api.Get("/customers/:id/addresses", crmFinanceHandler.ListCustomerAddresses)
	api.Get("/notifications", systemHandler.ListNotifications)
	api.Get("/audit-logs", systemHandler.ListAuditLogs)
	api.Get("/feature-flags", systemHandler.ListFeatureFlags)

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
