package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"lite-nas/shared/apireference"
	"lite-nas/shared/authtoken"
	"lite-nas/shared/browserauth"
	sharedconfig "lite-nas/shared/config"
	"lite-nas/shared/fileaccess"
	"lite-nas/shared/fileio"
	"lite-nas/shared/logger"
	"lite-nas/shared/messaging"
	"lite-nas/shared/modules"
	"lite-nas/shared/servicetoken"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

const configPath = "/etc/lite-nas/moments.conf"

// serviceConfig holds the existing LiteNAS infrastructure settings for Moments.
type serviceConfig struct {
	HTTP                         sharedconfig.HTTPConfig
	Messaging                    sharedconfig.MessagingConfig
	AuxiliaryURL                 string
	AuthTokens                   sharedconfig.AuthTokenConfig
	Logging                      sharedconfig.LoggingConfig
	CookieDomain                 string
	DatabasePath                 string
	FileServiceURL               string
	ThumbnailDir                 string
	WorkingDir                   string
	PlaceDataPath                string
	GeocoderURL                  string
	CaptionScript                string
	EmbeddingScript              string
	EmbeddingModel               string
	AutomaticCaptions            bool
	AutomaticMedia               bool
	AutomaticVectors             bool
	AutomaticTranslations        bool
	AllowParallelBackgroundTasks bool
}

// loadConfig reads the service listener, messaging, and browser cookie scope.
func loadConfig(path string) (serviceConfig, error) {
	reader, err := fileio.NewFileReader(path)
	if err != nil {
		return serviceConfig{}, err
	}
	iniFile, err := sharedconfig.LoadINI(reader)
	if err != nil {
		return serviceConfig{}, err
	}
	authConfig, err := sharedconfig.LoadSharedAuthTokenConfig(iniFile)
	if err != nil {
		return serviceConfig{}, err
	}
	httpConfig, err := sharedconfig.LoadHTTPConfig(iniFile)
	if err != nil {
		return serviceConfig{}, err
	}
	if err := validateListener(httpConfig.Address, "172.30.83.3:9091"); err != nil {
		return serviceConfig{}, err
	}
	domain := iniFile.Section("http").Key("cookie_domain").String()
	if err := browserauth.ValidateCookieDomain(domain); err != nil {
		return serviceConfig{}, err
	}
	databasePath := iniFile.Section("storage").Key("database_path").MustString("/var/lib/lite-nas/moments/moments.db")
	if fileaccess.ValidateHostPath(databasePath) != nil || databasePath == "/" {
		return serviceConfig{}, errors.New("Moments database path must be clean and absolute")
	}
	fileServiceURL := iniFile.Section("storage").Key("file_service_url").MustString("http://127.0.0.1:8082")
	thumbnailDir := iniFile.Section("storage").Key("thumbnail_dir").MustString("/var/lib/lite-nas/moments/thumbnails")
	if fileaccess.ValidateHostPath(thumbnailDir) != nil || thumbnailDir == "/" {
		return serviceConfig{}, errors.New("thumbnail_dir must be clean and absolute")
	}
	workingDir := iniFile.Section("storage").Key("working_dir").MustString("/home")
	if fileaccess.ValidateHostPath(workingDir) != nil {
		return serviceConfig{}, errors.New("working_dir must be clean and absolute")
	}
	placeDataPath := iniFile.Section("storage").Key("place_data_path").MustString("/usr/share/lite-nas/moments/cities1000.zip")
	if fileaccess.ValidateHostPath(placeDataPath) != nil {
		return serviceConfig{}, errors.New("place_data_path must be clean and absolute")
	}
	geocoderURL, err := sharedconfig.LoadGeocoderURL(iniFile)
	if err != nil {
		return serviceConfig{}, err
	}
	if geocoderURL != "" && os.Getenv("LITE_NAS_GEOCODER_RELAY") == "1" {
		geocoderURL = geocoderRelayURL
	}

	captionScript := "/usr/share/lite-nas/moments/caption_image.py"
	if storage := iniFile.Section("storage"); storage.HasKey("caption_script") {
		captionScript = storage.Key("caption_script").String()
	}
	if captionScript != "" && fileaccess.ValidateHostPath(captionScript) != nil {
		return serviceConfig{}, errors.New("caption_script must be a clean absolute path")
	}
	embeddingScript := "/usr/share/lite-nas/moments/embed_text.py"
	if storage := iniFile.Section("storage"); storage.HasKey("embedding_script") {
		embeddingScript = storage.Key("embedding_script").String()
	}
	if embeddingScript != "" && fileaccess.ValidateHostPath(embeddingScript) != nil {
		return serviceConfig{}, errors.New("embedding_script must be a clean absolute path")
	}
	embeddingModel := iniFile.Section("storage").Key("embedding_model").MustString("e5")
	if embeddingModel == "embeddinggemma" {
		// Preserve existing configuration files while retiring the heavier model.
		embeddingModel = "e5"
	}
	if embeddingModel != "e5" {
		return serviceConfig{}, errors.New("embedding_model must be e5")
	}
	automaticCaptions := true
	automaticMedia := true
	if iniFile.Section("storage").HasKey("automatic_media_scans") {
		value := iniFile.Section("storage").Key("automatic_media_scans").String()
		if value != "true" && value != "false" {
			return serviceConfig{}, errors.New("automatic_media_scans must be true or false")
		}
		automaticMedia = value == "true"
	}
	if iniFile.Section("storage").HasKey("automatic_captions") {
		value := iniFile.Section("storage").Key("automatic_captions").String()
		if value != "true" && value != "false" {
			return serviceConfig{}, errors.New("automatic_captions must be true or false")
		}
		automaticCaptions = value == "true"
	}
	automaticVectors := true
	if iniFile.Section("storage").HasKey("automatic_vectors") {
		value := iniFile.Section("storage").Key("automatic_vectors").String()
		if value != "true" && value != "false" {
			return serviceConfig{}, errors.New("automatic_vectors must be true or false")
		}
		automaticVectors = value == "true"
	}
	automaticTranslations := true
	if iniFile.Section("storage").HasKey("automatic_translations") {
		value := iniFile.Section("storage").Key("automatic_translations").String()
		if value != "true" && value != "false" {
			return serviceConfig{}, errors.New("automatic_translations must be true or false")
		}
		automaticTranslations = value == "true"
	}
	allowParallelTasks := false
	if iniFile.Section("storage").HasKey("allow_parallel_background_tasks") {
		value := iniFile.Section("storage").Key("allow_parallel_background_tasks").String()
		if value != "true" && value != "false" {
			return serviceConfig{}, errors.New("allow_parallel_background_tasks must be true or false")
		}
		allowParallelTasks = value == "true"
	}
	parsed, err := url.Parse(fileServiceURL)
	if err != nil || parsed.Scheme != "http" || parsed.Path != "" || parsed.RawQuery != "" || parsed.User != nil || parsed.Fragment != "" {
		return serviceConfig{}, errors.New("file_service_url must be a loopback or the dedicated File Service HTTP origin")
	}
	if err := validateListener(parsed.Host, "172.30.83.5:8082"); err != nil {
		return serviceConfig{}, errors.New("file_service_url must be a loopback or the dedicated File Service HTTP origin")
	}
	auxiliaryURL := iniFile.Section("messaging").Key("auxiliary_url").String()
	if auxiliaryURL != "" {
		endpoint, err := url.Parse(auxiliaryURL)
		if err != nil || endpoint.Scheme != "tls" || endpoint.Hostname() == "" || endpoint.Port() == "" ||
			endpoint.User != nil || endpoint.Path != "" || endpoint.ForceQuery || endpoint.RawQuery != "" || endpoint.Fragment != "" {
			return serviceConfig{}, errors.New("auxiliary_url must be a TLS NATS endpoint without credentials")
		}
	}
	return serviceConfig{HTTP: httpConfig, Messaging: authConfig.Messaging, AuxiliaryURL: auxiliaryURL, AuthTokens: authConfig.AuthTokens, Logging: authConfig.Logging, CookieDomain: domain, DatabasePath: databasePath, FileServiceURL: fileServiceURL, ThumbnailDir: thumbnailDir, WorkingDir: workingDir, PlaceDataPath: placeDataPath, GeocoderURL: geocoderURL, CaptionScript: captionScript, EmbeddingScript: embeddingScript, EmbeddingModel: embeddingModel, AutomaticCaptions: automaticCaptions, AutomaticMedia: automaticMedia, AutomaticVectors: automaticVectors, AutomaticTranslations: automaticTranslations, AllowParallelBackgroundTasks: allowParallelTasks}, nil
}

// validateListener keeps the Moments API behind the local Nginx proxy.
func validateListener(address, bridgeAddress string) error {
	if address == bridgeAddress {
		return nil
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if host != "127.0.0.1" && host != "::1" {
		return errors.New("HTTP listener must bind to loopback or its dedicated bridge endpoint")
	}
	return nil
}

// main starts the Moments API and exits on startup or listener errors.
func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, configPath); err != nil && !errors.Is(err, context.Canceled) {
		_, _ = fmt.Fprintf(os.Stderr, "moments: %v\n", err)
		os.Exit(1)
	}
}

// run assembles the shared auth client and serves the Moments skeleton API.
func run(ctx context.Context, path string) error {
	cfg, err := loadConfig(path)
	if err != nil {
		return err
	}
	certificate, err := os.ReadFile(cfg.AuthTokens.VerificationCert)
	if err != nil {
		return err
	}
	key, err := authtoken.ParseEd25519CertificatePublicKeyPEM(certificate)
	if err != nil {
		return err
	}
	verifier, err := authtoken.NewVerifier(authtoken.VerifierOptions{Issuer: cfg.AuthTokens.Issuer, Audience: cfg.AuthTokens.Audience, ClockSkew: cfg.AuthTokens.ClockSkew}, key)
	if err != nil {
		return err
	}
	infra, err := modules.NewCoreClientServerInfra("lite-nas-moments", cfg.Logging, cfg.Messaging)
	if err != nil {
		return err
	}
	defer infra.Close()
	store, err := openGalleryStore(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer store.close()
	places, err := loadCityIndex(cfg.PlaceDataPath)
	if err != nil {
		return fmt.Errorf("load offline city data: %w", err)
	}
	places.online = newReverseGeocoder(store, cfg.GeocoderURL)
	places.modelContext = ctx
	settings, err := newApplicationSettings(ctx, store.db, infra.Client, verifier, infra.Logger)
	if err != nil {
		return err
	}
	places.settings = settings
	auxiliaryClient := infra.Client
	if cfg.AuxiliaryURL != "" && cfg.AuxiliaryURL != cfg.Messaging.URL {
		auxiliaryConfig := cfg.Messaging
		auxiliaryConfig.URL = cfg.AuxiliaryURL
		auxiliaryConfig.UnixSocket = ""
		auxiliaryClient, err = messaging.NewClient(auxiliaryConfig, infra.Logger, messaging.NewJSONCodec())
		if err != nil {
			return fmt.Errorf("connect to the Moments NATS bridge: %w", err)
		}
		defer auxiliaryClient.Close()
		defer func() { _ = auxiliaryClient.Drain() }()
	}
	settings.modelClient = auxiliaryClient
	places.messaging = auxiliaryMessaging{Client: auxiliaryClient, settings: settings}
	places.captionScript = cfg.CaptionScript
	places.embeddingScript = cfg.EmbeddingScript
	places.embeddingModel = cfg.EmbeddingModel
	if places.captionScript != "" {
		places.captionWorker = &captionWorker{places: places, rpc: places.messaging}
	}
	if places.embeddingScript != "" {
		places.embeddingWorker = &embeddingWorker{rpc: places.messaging}
	}
	files := newFileServiceClient(cfg.FileServiceURL)
	auth := browserauth.NewAuthService(infra.Client, verifier, "moments")
	scans := newScanManager(store, auth, files, places)
	scans.automaticCaptions = cfg.AutomaticCaptions
	scans.automaticMedia = cfg.AutomaticMedia
	scans.automaticVectors = cfg.AutomaticVectors
	scans.automaticTranslations = cfg.AutomaticTranslations
	scans.allowParallel = cfg.AllowParallelBackgroundTasks
	scans.grants = infra.Client
	scans.tokens, err = servicetoken.NewManager(infra.Client, servicetoken.Options{Service: "lite-nas-moments"})
	if err != nil {
		return err
	}
	if err := scans.registerQueueRPC(infra.Server, infra.Client, verifier); err != nil {
		return err
	}
	if err := scans.registerAIMetadataCleanupRPC(infra.Server, infra.Client, verifier); err != nil {
		return err
	}
	if err := scans.resumeGrantJobs(ctx); err != nil {
		return err
	}
	if err := scans.resumeModelJobs(ctx); err != nil {
		return err
	}
	if err := settings.registerRPC(infra.Server); err != nil {
		return err
	}
	settings.reconcile(ctx)
	if err := scans.startQueueWorker(ctx); err != nil {
		return err
	}
	if err := scans.startBatchWorker(ctx); err != nil {
		return err
	}
	if cfg.AutomaticMedia || cfg.AutomaticCaptions || cfg.AutomaticVectors || cfg.AutomaticTranslations {
		if err := scans.startAutomaticSearch(ctx); err != nil {
			return err
		}
	}
	server := &http.Server{
		Addr:              cfg.HTTP.Address,
		Handler:           auditDeniedRequests(newRouterWithScanManager(auth, cfg.CookieDomain, store, files, cfg.ThumbnailDir, cfg.WorkingDir, infra.Client, scans), infra.Logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// Semantic queries may wait behind one serialized resident-model request.
		// Keep the response deadline below Nginx's 310-second proxy timeout.
		WriteTimeout: 300 * time.Second,
		IdleTimeout:  30 * time.Second,
	}
	results := make(chan error, 1)
	go func() { results <- server.ListenAndServe() }()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			return err
		}
		return ctx.Err()
	case err := <-results:
		return err
	}
}

// auditStatusWriter records only the HTTP status for a security audit entry.
type auditStatusWriter struct {
	http.ResponseWriter
	status int
}

// WriteHeader retains the status while preserving the original response.
func (writer *auditStatusWriter) WriteHeader(status int) {
	writer.status = status
	writer.ResponseWriter.WriteHeader(status)
}

// Unwrap preserves access to the original writer for HTTP response controllers.
func (writer *auditStatusWriter) Unwrap() http.ResponseWriter {
	return writer.ResponseWriter
}

// auditDeniedRequests logs rejected access without request paths or credentials.
func auditDeniedRequests(next http.Handler, log logger.Logger) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		observed := &auditStatusWriter{ResponseWriter: writer}
		next.ServeHTTP(observed, request)
		if observed.status == http.StatusUnauthorized || observed.status == http.StatusForbidden {
			log.Warn("security_audit event=http_access_denied", "status", observed.status)
		}
	})
}

// newRouter mounts the shared browser session flow for the Moments shell.
func newRouter(auth browserauth.AuthService, cookieDomain string) http.Handler {
	return newRouterWithStore(auth, cookieDomain, nil)
}

// newRouterWithStore mounts authenticated gallery metadata alongside the session API.
func newRouterWithStore(auth browserauth.AuthService, cookieDomain string, store *galleryStore) http.Handler {
	return newRouterWithDependencies(auth, cookieDomain, store, "http://127.0.0.1:8082")
}

// newRouterWithDependencies binds the metadata store and internal File Service origin.
func newRouterWithDependencies(auth browserauth.AuthService, cookieDomain string, store *galleryStore, fileServiceURL string) http.Handler {
	return newRouterWithClient(auth, cookieDomain, store, newFileServiceClient(fileServiceURL))
}

// newRouterWithClient keeps File Service transport injectable at the HTTP boundary.
func newRouterWithClient(auth browserauth.AuthService, cookieDomain string, store *galleryStore, files fileServiceClient) http.Handler {
	return newRouterWithRuntime(auth, cookieDomain, store, files, "", "/home", nil)
}

// newRouterWithRuntime mounts API routes with provisioned thumbnails and picker configuration.
func newRouterWithRuntime(auth browserauth.AuthService, cookieDomain string, store *galleryStore, files fileServiceClient, thumbnailDir, workingDir string, users subjectLookup, places ...*cityIndex) http.Handler {
	return newRouterWithScanManager(auth, cookieDomain, store, files, thumbnailDir, workingDir, users, newScanManager(store, auth, files, places...))
}

// newRouterWithScanManager mounts routes around the process-owned scan lifecycle.
func newRouterWithScanManager(auth browserauth.AuthService, cookieDomain string, store *galleryStore, files fileServiceClient, thumbnailDir, workingDir string, users subjectLookup, scans *scanManager) http.Handler {
	router := chi.NewMux()
	config := huma.DefaultConfig("LiteNAS Moments", "0.1.0")
	config.OpenAPIPath = "/api/openapi"
	config.DocsPath = ""
	api := humachi.New(router, config)
	router.Get("/api/docs", apireference.Handler("LiteNAS Moments API", "/api/openapi.json"))
	controller := authController{service: auth, cookieDomain: cookieDomain}
	authRoutes := taggedAPI(api, "auth")
	huma.Post(authRoutes, "/api/auth/login", controller.login)
	huma.Post(authRoutes, "/api/auth/password/start", controller.startPasswordChange)
	huma.Post(authRoutes, "/api/auth/password/reply", controller.replyPasswordChange)
	huma.Post(authRoutes, "/api/auth/refresh", controller.refresh)
	huma.Post(authRoutes, "/api/auth/logout", controller.logout)
	huma.Get(authRoutes, "/api/auth/me", controller.me)
	huma.Post(authRoutes, "/api/auth/mfa", controller.manageMFA)
	huma.Get(taggedAPI(api, "config"), "/api/config", controller.config(workingDir))
	if store != nil {
		mountGalleryRoutes(api, galleryController{auth: auth, store: store, files: files, scans: scans, thumbnailDir: thumbnailDir, workingDir: workingDir, users: users})
	}
	if scans != nil && scans.places != nil {
		if scans.places.settings != nil {
			scans.places.settings.mountHTTP(taggedAPI(api, "settings"))
		}
		models := aiModelsController{auth: auth, places: scans.places}
		modelRoutes := taggedAPI(api, "ai-models")
		huma.Get(modelRoutes, "/api/ai-models", models.list)
		huma.Post(modelRoutes, "/api/ai-models/{modelId}/reload", models.reload)
		huma.Post(modelRoutes, "/api/ai-models/{modelId}/restart", models.restart)
		huma.Post(modelRoutes, "/api/ai-models/{modelId}/upgrade", models.upgrade)
		huma.Post(modelRoutes, "/api/ai-models/{modelId}/unload", models.unload)
	}
	if scans != nil {
		mountQueueHTTPRoutes(api, auth, scans)
	}
	return browserauth.SameOrigin(router)
}
