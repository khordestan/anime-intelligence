package main

import (
	"context"
	"github.com/khordestan/anime-intelligence/internal/httpapi"
	"github.com/khordestan/anime-intelligence/internal/modules/catalog"
	"github.com/khordestan/anime-intelligence/internal/platform/analystopenai"
	"github.com/khordestan/anime-intelligence/internal/platform/identitymail"
	"github.com/khordestan/anime-intelligence/internal/platform/postgres"
	"github.com/khordestan/anime-intelligence/internal/platform/store"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	metricsServer, metricsListener, metrics, err := requestMetricsServer(os.Getenv("HTTP_METRICS_ADDR"))
	if err != nil {
		logger.Error("HTTP metrics configuration rejected", "error", err)
		os.Exit(1)
	}
	dsn, configErr := databaseURLFromEnv(os.Getenv)
	if configErr != nil {
		logger.Error("PostgreSQL configuration rejected", "error", configErr)
		os.Exit(1)
	}
	sender, configErr := identitySenderFromEnv(os.Getenv, dsn != "", metrics.SMTPObserver(httpapi.SMTPIdentity))
	if configErr != nil {
		logger.Error("identity mail requires PostgreSQL and complete valid delivery configuration")
		os.Exit(1)
	}
	releaseSender, configErr := releaseEmailSenderFromEnv(os.Getenv, dsn != "", metrics.SMTPObserver(httpapi.SMTPRelease))
	if configErr != nil {
		logger.Error("release email requires PostgreSQL and complete valid delivery configuration")
		os.Exit(1)
	}
	pushSender, configErr := releasePushFromEnv(os.Getenv, dsn != "")
	if configErr != nil {
		logger.Error("browser push requires PostgreSQL and valid delivery configuration")
		os.Exit(1)
	}
	var selector catalog.CatalogFieldSelector
	if key, model := os.Getenv("ANALYST_OPENAI_API_KEY"), os.Getenv("ANALYST_OPENAI_MODEL"); key != "" || model != "" {
		provider, err := analystopenai.New(key, model)
		if err != nil || dsn == "" {
			logger.Error("model-assisted analysis requires PostgreSQL and valid provider configuration")
			os.Exit(1)
		}
		selector = provider.Select
	}
	var handler http.Handler
	storage := "local-file"
	essentialsPath := os.Getenv("GLOBAL_ESSENTIALS_FILE")
	if dsn != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		db, err := postgres.Open(ctx, dsn)
		cancel()
		if err != nil {
			logger.Error("PostgreSQL runtime initialization failed; check schema and restricted runtime role")
			os.Exit(1)
		}
		defer db.Close()
		ctx, cancel = context.WithTimeout(context.Background(), 10*time.Second)
		essentials, err := loadEssentials(ctx, essentialsPath, db.Repository(""))
		cancel()
		if err != nil {
			logger.Error("Global Essentials initialization failed; check the reviewed manifest and canonical catalog")
			os.Exit(1)
		}
		var delivery *identitymail.Service
		if sender != nil {
			cipher, err := identityCipherFromEnv(os.Getenv)
			if err != nil {
				logger.Error("identity outbox key configuration failed")
				os.Exit(1)
			}
			outbox, err := db.IdentityOutbox(cipher)
			if err != nil {
				logger.Error("identity outbox initialization failed")
				os.Exit(1)
			}
			delivery = identitymail.NewDurableService(outbox, sender, logger)
			defer delivery.Close()
		}
		handler = httpapi.NewPostgresRouterWithPush(logger, db, delivery, essentials, selector, pushSender)
		{
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				runCredentialCleanup(ctx, db, logger, credentialCleanupInterval)
			}()
			defer func() {
				cancel()
				<-done
			}()
		}
		if releaseSender != nil {
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				runReleaseEmail(ctx, db, releaseSender, logger)
			}()
			defer func() {
				cancel()
				<-done
			}()
		}
		if pushSender != nil {
			metrics.MarkPushWorkerConfigured()
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() {
				defer close(done)
				runReleasePush(ctx, db, pushSender, logger, metrics)
			}()
			defer func() {
				cancel()
				<-done
			}()
		}
		storage = "postgresql"
	} else {
		if essentialsPath != "" {
			logger.Error("Global Essentials requires PostgreSQL")
			os.Exit(1)
		}
		dataPath := os.Getenv("DATA_FILE")
		if dataPath == "" {
			dataPath = "./data/local.json"
		}
		data, err := store.New(dataPath)
		if err != nil {
			logger.Error("load local data failed")
			os.Exit(1)
		}
		handler = httpapi.NewRouter(logger, data)
	}
	if metricsServer != nil {
		defer metricsServer.Close()
		handler = metrics.Wrap(handler)
		go func() {
			if err := metricsServer.Serve(metricsListener); err != nil && err != http.ErrServerClosed {
				logger.Error("HTTP metrics listener failed")
			}
		}()
	}
	addr := os.Getenv("HTTP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	server := &http.Server{Addr: addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	go func() {
		logger.Info("starting API", "addr", addr, "storage", storage)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("API server failed", "error", err)
			stop()
		}
	}()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}
