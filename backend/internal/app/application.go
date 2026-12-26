package app

import (
	"app/internal/config"
	"app/internal/logger"
	"app/internal/mcpbridge"
	"app/internal/mcpserver"
	"app/internal/middlewares"
	"app/internal/modules"
	platformcache "app/internal/platform/cache"
	"app/internal/platform/database"
	platformemail "app/internal/platform/email"
	"app/internal/routes"
	"app/internal/repositories"
	"app/internal/services"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
	"golang.org/x/time/rate"
)

type Application struct {
	server       *http.Server
	databasePool *pgxpool.Pool
	redisClient  *redis.Client
	logger       zerolog.Logger

	backgroundTasks []func(context.Context)
	closeMCP        func() error
}

func NewApplication(
	cfg config.Config,
	startupContext context.Context,
	appLogger zerolog.Logger,
) (*Application, error) {
	databasePool, err := database.NewPostgrePool(
		startupContext,
		cfg.DatabaseURL,
	)
	if err != nil {
		return nil, fmt.Errorf("create PostgreSQL pool: %w", err)
	}

	redisClient, err := platformcache.NewRedisClient(
		startupContext,
		cfg.RedisURL,
	)
	if err != nil {
		databasePool.Close()
		return nil, fmt.Errorf("create Redis client: %w", err)
	}

	verifyRateLimiter, err := middlewares.NewRateLimitingMiddleware(
		middlewares.RateLimitingConfig{
			Limit:           rate.Every(cfg.Registration.VerifyIPRefillInterval),
			Burst:           cfg.Registration.VerifyIPBurst,
			IdleTTL:         15 * time.Minute,
			CleanupInterval: time.Minute,
			LogInterval:     3 * time.Minute,
			MaxClients:      10_000,
		},
		logger.NewLogger(
			logger.NewLoggerConfig("./logs/rate-limiting.log"),
		),
	)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf("create verification rate limiter: %w", err)
	}

	resendRateLimiter, err := middlewares.NewRateLimitingMiddleware(
		middlewares.RateLimitingConfig{
			Limit:           rate.Every(cfg.Registration.VerifyIPRefillInterval),
			Burst:           cfg.Registration.VerifyIPBurst,
			IdleTTL:         15 * time.Minute,
			CleanupInterval: time.Minute,
			LogInterval:     3 * time.Minute,
			MaxClients:      10_000,
		},
		logger.NewLogger(
			logger.NewLoggerConfig("./logs/rate-limiting.log"),
		),
	)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf("create resend rate limiter: %w", err)
	}

	mailSender := platformemail.NewMailtrapSender(
		cfg.Mail.APIURL,
		cfg.Mail.APIToken,
		cfg.Mail.FromName,
		cfg.Mail.FromEmail,
		cfg.Registration.MailTimeout,
	)

	registerRateLimiter, err := middlewares.
		NewRateLimitingMiddleware(
			middlewares.RateLimitingConfig{
				Limit: rate.Every(
					cfg.Registration.IPRefillInterval,
				),
				Burst:           cfg.Registration.IPBurst,
				IdleTTL:         15 * time.Minute,
				CleanupInterval: time.Minute,
				LogInterval:     3 * time.Minute,
				MaxClients:      10_000,
			},
			logger.NewLogger(
				logger.NewLoggerConfig("./logs/rate-limiting.log"),
			),
		)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf(
			"create registration rate limiter: %w",
			err,
		)
	}

	loginRateLimiter, err := middlewares.
		NewRateLimitingMiddleware(
			middlewares.RateLimitingConfig{
				Limit: rate.Every(
					cfg.Auth.LoginIPRefillInterval,
				),
				Burst:           cfg.Auth.LoginIPBurst,
				IdleTTL:         15 * time.Minute,
				CleanupInterval: time.Minute,
				LogInterval:     3 * time.Minute,
				MaxClients:      10_000,
			},
			logger.NewLogger(
				logger.NewLoggerConfig("./logs/rate-limiting.log"),
			),
		)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf(
			"create logib rate limiter: %w",
			err,
		)
	}

	refreshRateLimiter, err := middlewares.
		NewRateLimitingMiddleware(
			middlewares.RateLimitingConfig{
				Limit: rate.Every(
					cfg.Auth.RefreshIPRefillInterval,
				),
				Burst:           cfg.Auth.LoginIPBurst,
				IdleTTL:         15 * time.Minute,
				CleanupInterval: time.Minute,
				LogInterval:     3 * time.Minute,
				MaxClients:      10_000,
			},
			logger.NewLogger(
				logger.NewLoggerConfig("./logs/rate-limiting.log"),
			),
		)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf(
			"create refresh session rate limiter: %w",
			err,
		)
	}

	if cfg.Environment == "prod" ||
		cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	engine := gin.New()

	if err := engine.SetTrustedProxies(nil); err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf("configure trusted proxies: %w", err)
	}

	authModule, err := modules.NewAuthModule(
		databasePool,
		redisClient,
		mailSender,
		cfg,
		appLogger,
		registerRateLimiter,
		verifyRateLimiter,
		resendRateLimiter,
		loginRateLimiter,
		refreshRateLimiter,
	)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf("create auth module: %w", err)
	}

	geographyModule := modules.NewGeographyModule(databasePool)

	marketModule := modules.NewMarketModule(databasePool)

	osmModule := modules.NewOSMModule(databasePool)

	assistantModule, err := modules.NewAssistantModule(databasePool,
		os.Getenv("GOOGLE_API_KEY"), os.Getenv("ASSISTANT_ANSWER_MODEL"),
	)
	if err != nil {
		_ = redisClient.Close()
		databasePool.Close()
		return nil, fmt.Errorf("create assistant module: %w", err)
	}
	// One MapSearchService shares provider throttling and token secret between the map and MCP.
	mapSearchPlaceDailyLimit, _ := strconv.Atoi(strings.TrimSpace(os.Getenv("VIETMAP_MAP_SEARCH_PLACE_DAILY_LIMIT")))
	mapSearchService := services.NewMapSearchService(
		repositories.NewSQLCMapSearchRepository(databasePool),
		strings.TrimSpace(os.Getenv("VIETMAP_API_KEY")), mapSearchPlaceDailyLimit,
	)
	var answerer services.ConversationAnswerer = assistantModule.Service()
	var closeMCP func() error
	if strings.EqualFold(strings.TrimSpace(os.Getenv("ASSISTANT_CHAT_ENGINE")), "mcp") {
		key := strings.TrimSpace(os.Getenv("GOOGLE_API_KEY"))
		if key == "" {
			key = strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
		}
		model := strings.TrimSpace(os.Getenv("MCP_ASK_MODEL"))
		if model == "" {
			model = strings.TrimSpace(os.Getenv("ASSISTANT_ANSWER_MODEL"))
		}
		if key == "" || model == "" {
			_ = redisClient.Close()
			databasePool.Close()
			return nil, errors.New("MCP chat cần GOOGLE_API_KEY và model sinh câu trả lời")
		}
		dsn := strings.TrimSpace(os.Getenv("MCP_DATABASE_URL"))
		if dsn == "" {
			dsn = cfg.DatabaseURL
		}
		readPool, initErr := mcpserver.OpenReadPool(startupContext, dsn)
		if initErr != nil {
			_ = redisClient.Close()
			databasePool.Close()
			return nil, initErr
		}
		server, initErr := mcpserver.NewServer(readPool, key, mapSearchService)
		if initErr != nil {
			_ = redisClient.Close()
			databasePool.Close()
			readPool.Close()
			return nil, fmt.Errorf("create MCP tool server: %w", initErr)
		}
		mcpReadAssistant, initErr := modules.NewAssistantModule(readPool, key, model)
		if initErr != nil {
			readPool.Close()
			_ = redisClient.Close()
			databasePool.Close()
			return nil, fmt.Errorf("create MCP advisory read service: %w", initErr)
		}
		mcpserver.RegisterAdvisory(server, mcpReadAssistant.Service())
		var closeDataset = func() {}

		datasetDSN := strings.TrimSpace(os.Getenv("MCP_DATASET_DATABASE_URL"))
		if datasetDSN != "" {
			datasetPool, datasetErr := mcpserver.OpenDatasetPool(
				startupContext, datasetDSN,
			)
			if datasetErr != nil {
				readPool.Close()
				_ = redisClient.Close()
				databasePool.Close()
				return nil, fmt.Errorf("create dataset pool: %w", datasetErr)
			}

			mcpserver.RegisterDatasetTools(server, datasetPool)
			closeDataset = datasetPool.Close
		}
		bridge, cleanup, initErr := mcpbridge.New(startupContext, server, key, model)
		if initErr != nil {
			_ = redisClient.Close()
			databasePool.Close()
			readPool.Close()
			return nil, fmt.Errorf("connect MCP chat: %w", initErr)
		}
		answerer, closeMCP = bridge, func() error {
			err := cleanup()
			closeDataset()
			readPool.Close()
			return err
		}
		if strings.EqualFold(strings.TrimSpace(os.Getenv("ASSISTANT_MCP_DEV_CHAT")), "true") {
			assistantModule.UseGeneralDevAnswerer(bridge)
		}
	}
	chatModule := modules.NewBrowserChatModule(databasePool, authModule.TokenManager(), cfg.CORSAllowedOrigins, answerer)

	moduleSet := []modules.Module{
		modules.NewHealthModule(),
		authModule,
		geographyModule,
		marketModule,
		osmModule,
		modules.NewEnterpriseModule(databasePool),
		modules.NewPlanningModule(databasePool),
		modules.NewMapSearchModuleWithService(mapSearchService),
		modules.NewLegalReaderModule(databasePool),
		chatModule,
		modules.NewGuestAssistantModule(assistantModule.Service(), answerer, cfg.Auth.SessionFingerprintSecret),
	}

	if os.Getenv("ASSISTANT_DEV_ROUTE") == "true" {
		moduleSet = append(moduleSet, assistantModule)
	}

	middlewareSet := []middlewares.Middleware{
		middlewares.NewRequestIDMiddleware(),
		middlewares.NewHttpLoggerMiddleware(
			logger.NewLogger(
				logger.NewLoggerConfig("./logs/http.log"),
			),
		),
		middlewares.NewRecoveryMiddleware(
			logger.NewLogger(
				logger.NewLoggerConfig("./logs/panic.log"),
			),
		),
		middlewares.NewCorsMiddleware(
			cfg.CORSAllowedOrigins,
		),
		middlewares.NewErrorHandlerMiddleware(appLogger),
	}

	routes.RegisterRoutes(
		engine,
		getRouters(moduleSet),
		middlewareSet,
	)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           engine,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      65 * time.Second, // Includes the legal assistant's 60 s request budget.
		IdleTimeout:       60 * time.Second,
	}

	return &Application{
		server:       server,
		databasePool: databasePool,
		redisClient:  redisClient,
		logger:       appLogger,
		closeMCP:     closeMCP,
		backgroundTasks: []func(context.Context){
			registerRateLimiter.RunCleanup,
			verifyRateLimiter.RunCleanup,
			resendRateLimiter.RunCleanup,
		},
	}, nil
}

func (app *Application) Run(ctx context.Context) error {
	backgroundContext, cancelBackground := context.WithCancel(ctx)
	defer cancelBackground()

	for _, runTask := range app.backgroundTasks {
		go runTask(backgroundContext)
	}

	serverErrorChannel := make(chan error, 1)

	go func() {
		serverErrorChannel <- app.server.ListenAndServe()
	}()

	app.logger.Info().
		Str("address", app.server.Addr).
		Msg("HTTP server started")

	select {
	case err := <-serverErrorChannel:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("HTTP server stopped unexpectedly: %w", err)

	case <-ctx.Done():
		shutdownContext, cancelShutdown := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancelShutdown()

		if err := app.server.Shutdown(shutdownContext); err != nil {
			return fmt.Errorf("shutdown HTTP server: %w", err)
		}

		serverErr := <-serverErrorChannel
		if serverErr != nil &&
			!errors.Is(serverErr, http.ErrServerClosed) {
			return fmt.Errorf(
				"HTTP server returned during shutdown: %w",
				serverErr,
			)
		}

		app.logger.Info().
			Msg("server shut down successfully")

		return nil
	}
}

func (app *Application) Close() error {
	var closeErrors []error
	if app.closeMCP != nil {
		closeErrors = append(closeErrors, app.closeMCP())
		app.closeMCP = nil
	}

	if app.redisClient != nil {
		if err := app.redisClient.Close(); err != nil {
			closeErrors = append(
				closeErrors,
				fmt.Errorf("close Redis client: %w", err),
			)
		}
	}

	if app.databasePool != nil {
		app.databasePool.Close()
	}

	return errors.Join(closeErrors...)
}

func getRouters(
	moduleSet []modules.Module,
) []routes.Router {
	routerSet := make([]routes.Router, 0, len(moduleSet))

	for _, moduleItem := range moduleSet {
		routerSet = append(
			routerSet,
			moduleItem.Router(),
		)
	}

	return routerSet
}
