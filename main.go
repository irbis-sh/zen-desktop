package main

import (
	"embed"
	"flag"
	"log"
	"os"

	"github.com/irbis-sh/zen-desktop/internal/app"
	"github.com/irbis-sh/zen-desktop/internal/config"
	"github.com/irbis-sh/zen-desktop/internal/logger"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	startOnDomReady := flag.Bool("start", false, "Start the service when DOM is ready")
	startHidden := flag.Bool("hidden", false, "Start the application in hidden mode")
	uninstallCA := flag.Bool("uninstall-ca", false, "Uninstall the CA and exit")
	flag.Parse()

	err := logger.SetupLogger()
	if err != nil {
		log.Printf("failed to setup logger: %v", err)
	}
	log.Printf("initializing the app; version=%q", config.Version)

	appConfig, err := config.New()
	if err != nil {
		log.Fatalf("failed to load config: %v", err)
	}

	zen, err := app.NewApp(appConfig, *startOnDomReady)
	if err != nil {
		log.Fatalf("failed to create app: %v", err)
	}

	if *uninstallCA {
		if err := zen.UninstallCA(); err != nil {
			// UninstallCA logs the error internally
			os.Exit(1)
		}

		log.Println("CA uninstalled successfully")
		return
	}

	if err := app.Run(zen, assets, *startHidden); err != nil {
		log.Fatal(err)
	}
}
