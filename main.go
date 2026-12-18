package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/SamyakNaranje/E-Commerce-Application/config"
	"github.com/SamyakNaranje/E-Commerce-Application/controllers"
	"github.com/SamyakNaranje/E-Commerce-Application/middleware"
	"github.com/SamyakNaranje/E-Commerce-Application/routes"
	"github.com/SamyakNaranje/E-Commerce-Application/services"
	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
)

func main() {
	migrate := flag.Bool("migrate", false, "create or update the MySQL schema and exit")
	dev := flag.Bool("dev", false, "run the Windows development launcher with live reload")
	noReload := flag.Bool("no-reload", false, "run the server without the development launcher")
	flag.Parse()
	if !*migrate && !*noReload && os.Getenv("SHOP_DEV_STAMP") == "" {
		mode, bind := developmentSettings()
		if *dev || (runtime.GOOS == "windows" && mode == "development") {
			if mode == "production" || runtime.GOOS != "windows" {
				log.Fatal("live reload requires a Windows development environment")
			}
			if err := runDevelopmentLauncher(bind); err != nil {
				log.Fatal(err)
			}
			return
		}
	}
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
	certificateFile, keyFile := os.Getenv("TLS_CERT_FILE"), os.Getenv("TLS_KEY_FILE")
	if (certificateFile == "") != (keyFile == "") {
		log.Fatal("TLS_CERT_FILE and TLS_KEY_FILE must be configured together")
	}
	var tlsConfig *tls.Config
	if certificateFile != "" {
		certificate, err := tls.LoadX509KeyPair(certificateFile, keyFile)
		if err != nil {
			log.Fatal("could not load the configured HTTPS certificate and private key")
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{certificate}}
		if err := os.Setenv("COOKIE_SECURE", "true"); err != nil {
			log.Fatal("could not enable secure cookies")
		}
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
		proxies := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES"))
		if proxies == "" {
			proxies = "127.0.0.1,::1"
		}
		trustedProxies := strings.Split(proxies, ",")
		for i := range trustedProxies {
			trustedProxies[i] = strings.TrimSpace(trustedProxies[i])
		}
		httpsOnly, err := middleware.RequireProductionHTTPS(trustedProxies)
		if err != nil {
			log.Fatal(err)
		}
		if err := r.SetTrustedProxies(trustedProxies); err != nil {
			log.Fatal("invalid trusted proxies")
		}
		r.Use(httpsOnly)
	}
	routes.Register(r, db)
	jobContext, stopJobs := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stopJobs()
	go controllers.RunUPIExpiry(jobContext, db)
	go controllers.RunLateRefunds(jobContext, db)
	go (services.Auth{DB: db}).RunSessionCleanup(jobContext)
	go (services.WebPush{DB: db}).Run(jobContext)
	go (services.OrderEventSMS{DB: db}).Run(jobContext)
	go (services.DeliveryReceiptSMS{DB: db}).Run(jobContext)
	const port = "4200"
	bind := os.Getenv("BIND_ADDRESS")
	if bind == "" {
		bind = "127.0.0.1"
	}
	server := &http.Server{Addr: net.JoinHostPort(bind, port), Handler: r, TLSConfig: tlsConfig, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	slog.Info("Shop server starting", "address", server.Addr, "https", tlsConfig != nil)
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
	if tlsConfig != nil {
		err = server.ListenAndServeTLS("", "")
	} else {
		err = server.ListenAndServe()
	}
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	<-shutdownDone
}

// Read only the launcher settings before loading .env so each rebuilt child
// reads the latest configuration rather than inheriting stale values.
func developmentSettings() (mode, bind string) {
	settings, _ := godotenv.Read()
	mode, ok := os.LookupEnv("APP_ENV")
	if !ok {
		mode = settings["APP_ENV"]
	}
	bind, ok = os.LookupEnv("BIND_ADDRESS")
	if !ok {
		bind = settings["BIND_ADDRESS"]
	}
	return mode, bind
}

func developmentPowerShell() (string, error) {
	// Windows PowerShell can be installed without its directory being on PATH.
	candidates := []string{
		filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"),
		filepath.Join(os.Getenv("ProgramFiles"), "PowerShell", "7", "pwsh.exe"),
		"powershell.exe",
		"pwsh.exe",
	}
	for _, candidate := range candidates {
		if path, err := exec.LookPath(candidate); err == nil && filepath.IsAbs(path) {
			return path, nil
		}
	}
	return "", errors.New("live reload requires Windows PowerShell or PowerShell 7. Use go run . -no-reload to start on port 4200 without file watching")
}

func runDevelopmentLauncher(bind string) error {
	shell, err := developmentPowerShell()
	if err != nil {
		return err
	}
	args := []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", "dev.ps1"}
	if bind == "0.0.0.0" {
		args = append(args, "-Lan")
	} else if bind != "" {
		args = append(args, "-BindAddress", bind)
	}
	cmd := exec.Command(shell, args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
