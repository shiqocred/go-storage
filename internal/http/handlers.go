package httpapi

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v3"

	"react-storage/internal/metadata"
	"react-storage/internal/storage"
)

type Handler struct {
	store *storage.Filesystem
	repo  *metadata.Repository
}

func NewHandler(store *storage.Filesystem, repo *metadata.Repository) *Handler {
	return &Handler{store: store, repo: repo}
}

func (h *Handler) Register(app *fiber.App) {
	app.Get("/healthz", h.health)

	api := app.Group("/v1")
	api.Post("/files", h.uploadStream)
	api.Get("/files/:id", h.viewFile)
	api.Get("/files/:id/meta", h.getMetadata)
	api.Delete("/files/:id", h.deleteFile)
}

func (h *Handler) health(c fiber.Ctx) error {
	return c.JSON(fiber.Map{"status": "ok"})
}

func (h *Handler) uploadStream(c fiber.Ctx) error {
	req, err := readUploadRequest(c)
	if err != nil {
		return respondError(c, fiber.StatusBadRequest, err.Error())
	}

	stored, err := h.store.Store(req.Folder, req.ID, req.OriginalName, req.ContentType, c.Request().BodyStream())
	if err != nil {
		return respondStorageError(c, err)
	}

	file, err := h.repo.Upsert(c.Context(), metadata.File{
		ID:               req.ID,
		Folder:           stored.Folder,
		OriginalName:     req.OriginalName,
		StoredName:       stored.StoredName,
		RelativePath:     stored.RelativePath,
		ContentType:      req.ContentType,
		Size:             stored.Size,
		ProductID:        req.ProductID,
		ExternalMetaJSON: req.Metadata,
	})
	if err != nil {
		_ = h.store.Delete(stored.RelativePath)
		return respondError(c, fiber.StatusInternalServerError, err.Error())
	}
	return c.Status(fiber.StatusCreated).JSON(file)
}

func (h *Handler) viewFile(c fiber.Ctx) error {
	file, err := h.repo.Get(c.Context(), c.Params("id"))
	if err != nil {
		return respondMetadataError(c, err)
	}
	opened, err := h.store.Open(file.RelativePath)
	if err != nil {
		return respondStorageError(c, err)
	}
	c.Set(fiber.HeaderContentType, contentTypeOrDefault(file.ContentType))
	c.Set(fiber.HeaderContentDisposition, fmt.Sprintf(`inline; filename="%s"`, safeHeaderFilename(firstNonEmpty(file.OriginalName, file.StoredName))))
	return c.SendStream(opened, int(file.Size))
}

func (h *Handler) getMetadata(c fiber.Ctx) error {
	file, err := h.repo.Get(c.Context(), c.Params("id"))
	if err != nil {
		return respondMetadataError(c, err)
	}
	return c.JSON(file)
}

func (h *Handler) deleteFile(c fiber.Ctx) error {
	file, err := h.repo.Get(c.Context(), c.Params("id"))
	if err != nil {
		return respondMetadataError(c, err)
	}
	if err := h.store.Delete(file.RelativePath); err != nil {
		return respondStorageError(c, err)
	}
	if err := h.repo.Delete(c.Context(), file.ID); err != nil {
		return respondMetadataError(c, err)
	}
	return c.SendStatus(fiber.StatusNoContent)
}

type uploadRequest struct {
	ID           string
	Folder       string
	OriginalName string
	ContentType  string
	ProductID    string
	Metadata     string
}

func readUploadRequest(c fiber.Ctx) (uploadRequest, error) {
	req := uploadRequest{
		ID:           firstNonEmpty(c.Get("X-File-Id"), c.Query("fileId")),
		Folder:       firstNonEmpty(c.Get("X-Folder"), c.Query("folder")),
		OriginalName: firstNonEmpty(c.Get("X-Filename"), c.Query("filename")),
		ContentType:  firstNonEmpty(c.Get("Content-Type"), "application/octet-stream"),
		ProductID:    firstNonEmpty(c.Get("X-Product-Id"), c.Query("productId")),
		Metadata:     firstNonEmpty(c.Get("X-Metadata"), c.Query("metadata")),
	}
	if strings.TrimSpace(req.ID) == "" {
		return uploadRequest{}, errors.New("X-File-Id is required; generate cuid2 in Next.js backend")
	}
	if strings.TrimSpace(req.Folder) == "" {
		return uploadRequest{}, errors.New("X-Folder is required; decide folder in Next.js backend")
	}
	return req, nil
}

func respondMetadataError(c fiber.Ctx, err error) error {
	if errors.Is(err, metadata.ErrNotFound) {
		return respondError(c, fiber.StatusNotFound, "file not found")
	}
	return respondError(c, fiber.StatusInternalServerError, err.Error())
}

func respondStorageError(c fiber.Ctx, err error) error {
	if errors.Is(err, storage.ErrInvalidPath) {
		return respondError(c, fiber.StatusBadRequest, "invalid storage path")
	}
	return respondError(c, fiber.StatusInternalServerError, err.Error())
}

func respondError(c fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{
		"error":   http.StatusText(status),
		"message": message,
	})
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func contentTypeOrDefault(value string) string {
	if strings.TrimSpace(value) == "" {
		return "application/octet-stream"
	}
	return value
}

func safeHeaderFilename(value string) string {
	return strings.ReplaceAll(strings.ReplaceAll(value, "\\", "_"), "\"", "_")
}
