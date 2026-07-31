package main

import (
	"context"
	"log"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/cors"
	"github.com/gofiber/fiber/v3/middleware/recover"

	"react-storage/internal/config"
	httpapi "react-storage/internal/http"
	"react-storage/internal/metadata"
	"react-storage/internal/storage"
)

func main() {
	cfg := config.Load()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	repo, err := metadata.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("init metadata repository: %v", err)
	}

	store, err := storage.NewFilesystem(cfg.StorageRoot)
	if err != nil {
		log.Fatalf("init filesystem storage: %v", err)
	}
	defer func() {
		if err := repo.Close(); err != nil {
			log.Printf("close metadata repository: %v", err)
		}
	}()

	app := fiber.New(fiber.Config{
		StreamRequestBody:            true,
		DisablePreParseMultipartForm: true,
		BodyLimit:                    int(cfg.MaxBodyBytes),
		ReduceMemoryUsage:            true,
		EnableSplittingOnParsers:     true,
	})
	app.Use(recover.New())
	app.Use(cors.New(cors.Config{
		AllowOrigins: cfg.CORSOrigins,
		AllowMethods: []string{fiber.MethodGet, fiber.MethodPost, fiber.MethodDelete, fiber.MethodOptions},
		AllowHeaders: []string{
			fiber.HeaderContentType,
			fiber.HeaderContentLength,
			"X-File-Id",
			"X-Folder",
			"X-Filename",
			"X-Product-Id",
			"X-Metadata",
		},
		ExposeHeaders: []string{
			fiber.HeaderContentType,
			fiber.HeaderContentDisposition,
			fiber.HeaderContentLength,
		},
		MaxAge: 600,
	}))

	handler := httpapi.NewHandler(store, repo)
	handler.Register(app)

	log.Printf("storage service listening on %s; root=%s", cfg.Address, store.Root())
	if err := app.Listen(cfg.Address); err != nil {
		log.Fatalf("listen: %v", err)
	}
}
