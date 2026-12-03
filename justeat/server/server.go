package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"text/template"

	"github.com/WiiLink24/DemaeJustEat/demae"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/logrusorgru/aurora/v4"
	"golang.org/x/oauth2"
)

var (
	ctx            = context.Background()
	pool           *pgxpool.Pool
	authConfig     *demae.AppAuthConfig
	verifier       *oidc.IDTokenVerifier
	deviceVerifier *oidc.IDTokenVerifier
)

func checkError(err error) {
	if err != nil {
		log.Fatalf("Demae Just Eat Payment Server has encountered an error! Reason: %v\n", err)
	}
}

func RunServer(config *demae.Config) {
	// OAuth2 config
	provider, err := oidc.NewProvider(ctx, config.OIDCConfig.Provider)
	if err != nil {
		log.Fatalf("Failed to create OIDC provider: %v", err)
	}

	deviceProvider, err := oidc.NewProvider(ctx, config.OIDCConfig.DeviceProvider)
	if err != nil {
		log.Fatalf("Failed to create OIDC provider: %v", err)
	}

	authConfig = &demae.AppAuthConfig{
		OAuth2Config: &oauth2.Config{
			ClientID:     config.OIDCConfig.ClientID,
			ClientSecret: config.OIDCConfig.ClientSecret,
			RedirectURL:  config.OIDCConfig.RedirectURL,
			Scopes:       config.OIDCConfig.Scopes,
			Endpoint:     provider.Endpoint(),
		},
		Provider: provider,
	}

	verifier = provider.Verifier(&oidc.Config{ClientID: config.OIDCConfig.ClientID})
	deviceVerifier = deviceProvider.Verifier(&oidc.Config{ClientID: config.OIDCConfig.DeviceClientID})

	// Open a Postgres pool for this goroutine only.
	dbString := fmt.Sprintf("postgres://%s:%s@%s/%s", config.SQLUser, config.SQLPass, config.SQLAddress, config.SQLDB)
	pool, err = pgxpool.New(ctx, dbString)
	checkError(err)

	defer pool.Close()

	// Set up HTTP
	if config.IsDebug {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.Default()
	r.SetFuncMap(template.FuncMap{
		"formatDecimal": demae.FormatDecimal,
	})
	r.LoadHTMLGlob("./justeat/templates/*")

	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusPermanentRedirect, "/login")
	})

	r.GET("/login", LoginPage)
	r.GET("/start", StartPanelHandler)
	r.GET("/authorize", FinishPanelHandler)
	r.GET("/loginurls.json", getLoginData)

	auth := r.Group("/")
	auth.Use(AuthenticationMiddleware(verifier))
	{
		auth.GET("/pay", displayPaymentScreen)
		auth.POST("/finalize", finalizePayment)
		auth.POST("/cancel", cancelPayment)
	}

	authLink := r.Group("/")
	authLink.Use(AuthenticationLinkerMiddleware(deviceVerifier))
	{
		authLink.POST("/link", saveUserData)
	}

	fmt.Printf("Starting HTTP connection (%s)...\n%s\n", aurora.Yellow(config.JustEatAddress), aurora.Green("Just Eat Payment server connected!"))
	log.Fatal(r.Run(config.JustEatAddress))
}
