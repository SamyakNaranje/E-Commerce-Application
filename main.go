package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/controllers"
	"github.com/SamyakNaranje/E-Commerce-Application/routes"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	migrate := flag.Bool("migrate", false, "create or update the MySQL schema and exit")
	flag.Parse()
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("unable to load .env configuration")
	}
	db, err := config.Database()
	if err != nil {
		log.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		log.Fatal(err)
	}
	defer sqlDB.Close()
	if *migrate {
		if err := config.Migrate(db); err != nil {
			log.Fatalf("MySQL schema migration failed: %v", err)
		}
		log.Print("MySQL schema is ready")
		return
	}
	if len(os.Getenv("JWT_SECRET")) < 32 {
		log.Fatal("JWT_SECRET must contain at least 32 bytes")
	}
	production := os.Getenv("APP_ENV") == "production"
	origin := os.Getenv("APP_ORIGIN")
	if production {
		u, e := url.Parse(origin)
		if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || os.Getenv("COOKIE_SECURE") == "false" {
			log.Fatal("production requires HTTPS APP_ORIGIN and secure cookies")
		}
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.CustomRecovery(func(c *gin.Context, _ interface{}) {
		log.Print("request panic recovered")
		c.AbortWithStatusJSON(500, gin.H{"error": "internal server error"})
	}))
	if err := r.SetTrustedProxies(nil); err != nil {
		log.Fatal(err)
	}
	if production {
		proxies := os.Getenv("TRUSTED_PROXIES")
		if proxies != "" {
			if err := r.SetTrustedProxies(strings.Split(proxies, ",")); err != nil {
				log.Fatal("invalid trusted proxies")
			}
		}
	}
	routes.Register(r, db)
	jobContext, stopJobs := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stopJobs()
	go controllers.RunUPIExpiry(jobContext, db)
	go (services.Auth{DB: db}).RunSessionCleanup(jobContext)
	const port = "8080"
	bind := os.Getenv("BIND_ADDRESS")
	if bind == "" {
		bind = "127.0.0.1"
	}
	server := &http.Server{Addr: net.JoinHostPort(bind, port), Handler: r, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	slog.Info("Shop server starting", "address", server.Addr)
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-jobContext.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(ctx); err != nil {
			slog.Error("Shop server shutdown failed", "error", err)
		}
	}()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-shutdownDone
}
