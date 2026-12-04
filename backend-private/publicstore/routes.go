package publicstore

import (
	"bytes"
	"errors"
	"home-v4/core/served"
	"io"
	"strings"

	"home-v4/core/auth"

	"github.com/gofiber/fiber/v3"
)

const (
	PublicStorePrefix = "/api/public/"
	UploadPath        = "/api/public/upload"
	publicManageSlug  = "manage/"

	// the short link a public file is shared with, outside /api so it reads
	// like an address and not like an interface
	PublicFilePath = "/f"
)

func Router(r fiber.Router) {
	r.
		Get("/files", listPublicFiles).
		Get("/files/:id", downloadPublicFile).
		Get("/files/:id/:name", downloadPublicFile).
		Put("/upload", uploadPublicFile).
		Post("/upload", uploadPublicFile)

	r.Group("/manage").
		Get("/settings", publicStoreSettings).
		Post("/settings", setPublicStoreSettings).
		Post("/settings/key", rotatePublicStoreKey).
		Post("/delete", deletePublicFile)
}

// Links mounts the short address a public file is handed out with: it is
// meant to be sent to someone, so it sits outside /api and needs no account.
func Links(app *fiber.App) {
	app.Get(PublicFilePath+"/:id", DownloadPublicFile)
	app.Get(PublicFilePath+"/:id/:name", DownloadPublicFile)
}

// Unguarded says a public file is readable without a session, while
// everything under manage/ is not.
func Unguarded(c fiber.Ctx) bool {
	path := c.Path()

	return strings.HasPrefix(path, PublicStorePrefix) &&
		!strings.HasPrefix(path, PublicStorePrefix+publicManageSlug)
}

type publicTarget struct {
	ID string `json:"id"`
}

type publicSettingsInput struct {
	UploadsOpen *bool `json:"uploads_open"`
}

func publicError(c fiber.Ctx, status int, code string) error {
	return c.Status(status).JSON(fiber.Map{"error": code})
}

func publicResult(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, ErrNotFound):
		return publicError(c, fiber.StatusNotFound, "not_found")
	case errors.Is(err, ErrInvalidName):
		return publicError(c, fiber.StatusBadRequest, "invalid_name")
	case errors.Is(err, ErrTooLarge):
		return publicError(c, fiber.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, ErrFull):
		return publicError(c, fiber.StatusInsufficientStorage, "store_full")
	case errors.Is(err, ErrClosed):
		return publicError(c, fiber.StatusUnauthorized, "uploads_closed")
	default:
		return publicError(c, fiber.StatusInternalServerError, "internal")
	}
}

func listPublicFiles(c fiber.Ctx) error {
	files, err := List()
	if err != nil {
		return publicResult(c, err)
	}

	usage, err := CurrentUsage()
	if err != nil {
		return publicResult(c, err)
	}

	return c.JSON(fiber.Map{"files": files, "usage": usage})
}

// DownloadPublicFile also serves the short /f/<id>/<name> link, which sits
// outside the api group and so never asks for a session.
func DownloadPublicFile(c fiber.Ctx) error {
	return downloadPublicFile(c)
}

func downloadPublicFile(c fiber.Ctx) error {
	file, handle, err := Open(c.Params("id"))
	if err != nil {
		return publicResult(c, err)
	}

	return served.File(c, handle, file.Name, file.ContentType)
}

func uploadPublicFile(c fiber.Ctx) error {
	allowed, err := MayUpload(firstFilled(c.Query("key"), c.Get("X-Upload-Key")))
	if err != nil {
		return publicResult(c, err)
	}
	if !allowed {
		return publicResult(c, ErrClosed)
	}

	name := firstFilled(c.Query("name"), c.Get("X-File-Name"))
	uploader := strings.TrimSpace(c.Query("from"))

	var body io.Reader = c.Request().BodyStream()
	if body == nil {
		body = bytes.NewReader(c.Body())
	}

	if form, formErr := c.FormFile("file"); formErr == nil {
		opened, openErr := form.Open()
		if openErr != nil {
			return publicResult(c, openErr)
		}
		defer opened.Close()
		body = opened
		if name == "" {
			name = form.Filename
		}
	}

	file, err := Upload(name, uploader, body)
	if err != nil {
		return publicResult(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(file)
}

func publicStoreSettings(c fiber.Ctx) error {
	settings, err := CurrentSettings()
	if err != nil {
		return publicResult(c, err)
	}

	return c.JSON(settings)
}

func setPublicStoreSettings(c fiber.Ctx) error {
	var body publicSettingsInput
	if err := c.Bind().JSON(&body); err != nil || body.UploadsOpen == nil {
		return publicError(c, fiber.StatusBadRequest, "invalid_body")
	}

	if err := SetUploadsOpen(*body.UploadsOpen); err != nil {
		return publicResult(c, err)
	}

	return publicStoreSettings(c)
}

func rotatePublicStoreKey(c fiber.Ctx) error {
	if _, err := RotateKey(); err != nil {
		return publicResult(c, err)
	}

	return publicStoreSettings(c)
}

func deletePublicFile(c fiber.Ctx) error {
	var body publicTarget
	if err := c.Bind().JSON(&body); err != nil || body.ID == "" {
		return publicError(c, fiber.StatusBadRequest, "invalid_body")
	}

	_ = fiber.Locals[*auth.User](c, auth.ContextKey)
	if err := Delete(body.ID); err != nil {
		return publicResult(c, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

func firstFilled(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}

	return ""
}
