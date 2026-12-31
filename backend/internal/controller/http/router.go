package http

import (
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"

	_ "github.com/jes-labs/inlet/docs"
	"github.com/jes-labs/inlet/internal/usecase"
)

// NewRouter assembles middleware and routes.
func NewRouter(l *slog.Logger, h *Handlers, admin *AdminHandlers, validateSession AdminSessionValidator, lookupAPIKey KeyLookup, rateLimitPerMin int, appEnv string) http.Handler {
	// Set Gin to release mode in production for maximum throughput
	gin.SetMode(gin.ReleaseMode)

	// Create a plain engine without default Logger/Recovery to avoid duplicate processing
	r := gin.New()

	// Global Outer Middleware: RequestID -> Recover -> Logging -> RateLimit
	r.Use(
		RequestIDMiddleware(),
		RecoverMiddleware(l),
		LoggingMiddleware(l),
		RateLimitMiddleware(rateLimitPerMin),
	)

	// Public Health Endpoint
	r.GET("/healthz", h.healthz)

	if appEnv != "production" {
		r.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
	}

	if h.Status != nil {
		r.GET("/v1/status", serviceStatus(h.Status)) // public
	}

	// Customer Surface (FR-TEN-1/2): API Key Protected Group
	v1 := r.Group("/v1")
	v1.Use(APIKeyAuthMiddleware(lookupAPIKey))
	{
		v1.POST("/wallets", h.createWallet)
		v1.GET("/wallets", h.listWallets)
		v1.GET("/wallets/:id", h.getWallet)
		v1.GET("/transfers", h.listTransfers)
		v1.GET("/transfers/:id", h.getTransfer)
		v1.GET("/transfers/:id/proof", h.getProof)
		v1.POST("/deposits/find", h.findDeposit)
		v1.GET("/analytics/volume", h.getVolumeAnalytics)
		v1.POST("/wallets/:id/deposit-routes", h.createDepositRoute)
		v1.GET("/deposit-routes/:id", h.getDepositRoute)
		v1.DELETE("/deposit-routes/:id", h.deactivateDepositRoute)
		v1.GET("/proof-batches", h.listProofBatches)
		v1.GET("/webhook-events", h.listWebhookEvents)
		v1.GET("/webhook-endpoints", h.listWebhookEndpoints)
		v1.POST("/webhook-endpoints", h.createWebhookEndpoint)
		v1.DELETE("/webhook-endpoints/:id", h.deactivateWebhookEndpoint)
	}

	// Business accounts: sign-up, sign-in, team and keys
	if h.Business != nil {
		newBusinessHandlers(h.Business).register(r)
	}

	// Admin Surface (FR-ADM-1): Public login + Session Protected Endpoints
	adminGroup := r.Group("/admin")
	{
		adminGroup.POST("/login", admin.login)
		adminGroup.POST("/login/code", admin.loginCode)

		// Pre-configure role middleware instances
		opsOnly := RequireAdminRole(usecase.RoleSuperadmin, usecase.RoleOps)
		superadminOnly := RequireAdminRole(usecase.RoleSuperadmin)
		allRoles := RequireAdminRole(usecase.RoleSuperadmin, usecase.RoleOps, usecase.RoleSupport, usecase.RoleReadOnly)

		// Session Protected Admin Endpoints
		adminAuth := adminGroup.Group("")
		adminAuth.Use(AdminSessionAuthMiddleware(validateSession))
		{
			// Operations & Superadmin management
			adminAuth.POST("/monitored-accounts", opsOnly, admin.createMonitoredAccount)
			adminAuth.DELETE("/monitored-accounts/:id", opsOnly, admin.deactivateMonitoredAccount)
			adminAuth.POST("/api-keys", opsOnly, admin.createAPIKey)
			adminAuth.DELETE("/api-keys/:id", opsOnly, admin.deactivateAPIKey)

			// Staff console
			adminAuth.GET("/me", allRoles, admin.me)
			adminAuth.POST("/logout", allRoles, admin.logout)
			adminAuth.GET("/transfers", allRoles, admin.listStaffTransfers)
			adminAuth.GET("/transfers/:id/routes", allRoles, admin.listRoutesForTransfer)
			adminAuth.GET("/audit", allRoles, admin.listAudit)
			adminAuth.GET("/staff", allRoles, admin.listStaff)
			adminAuth.GET("/monitored-accounts", allRoles, admin.listMonitoredAccounts)
			adminAuth.GET("/assets", allRoles, admin.listStaffAssets)
			adminAuth.POST("/assets/:id/approve", opsOnly, admin.setAssetApproval(true))
			adminAuth.POST("/assets/:id/withdraw-approval", opsOnly, admin.setAssetApproval(false))

			// Superadmin-only management
			adminAuth.POST("/staff", superadminOnly, admin.createStaff)
			adminAuth.DELETE("/staff/:id", superadminOnly, admin.deactivateStaff)

			adminAuth.POST("/reconciliation-cases", opsOnly, admin.openReconciliationCase)
			adminAuth.POST("/reconciliation-cases/:id/assign", opsOnly, admin.assignReconciliationCase)
			adminAuth.POST("/reconciliation-cases/:id/resolve", opsOnly, admin.resolveReconciliationCase)
			adminAuth.POST("/reconciliation-cases/:id/write-off", opsOnly, admin.writeOffReconciliationCase)
			adminAuth.GET("/reconciliation-queue", allRoles, admin.listReconciliationQueue)
			adminAuth.POST("/chains/:id/halt", opsOnly, admin.haltChain)
			adminAuth.POST("/chains/:id/resume", opsOnly, admin.resumeChain)
			adminAuth.GET("/chain-health", allRoles, admin.listChainHealth)
			adminAuth.GET("/webhook-health", allRoles, admin.listWebhookHealth)
			adminAuth.GET("/customers", allRoles, admin.listCustomers)
			adminAuth.POST("/customers", opsOnly, admin.createCustomer)
			adminAuth.GET("/customers/:id", allRoles, admin.getCustomer)
			adminAuth.GET("/customers/:id/api-keys", allRoles, admin.listAPIKeys)
			adminAuth.POST("/customers/:id/owner-link", opsOnly, admin.createOwnerLink)
			adminAuth.POST("/customers/:id/kyc-status", opsOnly, admin.setCustomerKYCStatus)
		}
	}

	return r
}
