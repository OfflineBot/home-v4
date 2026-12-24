package domainpage

import (
	"bytes"
	"errors"
	"io"
	"strings"

	"home-v4/backend/services/domain_page/releases"

	"github.com/gofiber/fiber/v3"
)

const (
	ReleasesPrefix     = "/api/releases"
	ReleasesUploadPath = "/api/releases/upload"
)

// ReleasesRouter is open to everyone: listing and downloading need no
// account, and an upload is let in by the key alone, so a build script can
// publish without a session.
func ReleasesRouter(r fiber.Router) {
	r.
		Get("/", listReleases).
		Get("/files/:id", downloadRelease).
		Get("/files/:id/:name", downloadRelease).
		Put("/upload", uploadRelease).
		Post("/upload", uploadRelease)
}

// ReleasesManageRouter sits behind the admin check.
func ReleasesManageRouter(r fiber.Router) {
	r.
		Get("/key", releaseKey).
		Post("/key", rotateReleaseKey).
		Post("/delete", deleteRelease)
}

func IsReleasesPath(c fiber.Ctx) bool {
	path := strings.TrimSuffix(c.Path(), "/")

	return path == ReleasesPrefix || strings.HasPrefix(path, ReleasesPrefix+"/")
}

func releaseError(c fiber.Ctx, status int, code string) error {
	return c.Status(status).JSON(fiber.Map{"error": code})
}

func releaseResult(c fiber.Ctx, err error) error {
	switch {
	case errors.Is(err, releases.ErrNotFound):
		return releaseError(c, fiber.StatusNotFound, "not_found")
	case errors.Is(err, releases.ErrInvalidName):
		return releaseError(c, fiber.StatusBadRequest, "invalid_name")
	case errors.Is(err, releases.ErrTooLarge):
		return releaseError(c, fiber.StatusRequestEntityTooLarge, "too_large")
	case errors.Is(err, releases.ErrFull):
		return releaseError(c, fiber.StatusInsufficientStorage, "store_full")
	case errors.Is(err, releases.ErrForbidden):
		return releaseError(c, fiber.StatusUnauthorized, "wrong_key")
	default:
		return releaseError(c, fiber.StatusInternalServerError, "internal")
	}
}

func listReleases(c fiber.Ctx) error {
	files, err := releases.List()
	if err != nil {
		return releaseResult(c, err)
	}

	return c.JSON(fiber.Map{"files": files})
}

func downloadRelease(c fiber.Ctx) error {
	file, handle, err := releases.Open(c.Params("id"))
	if err != nil {
		return releaseResult(c, err)
	}

	return sendFile(c, handle, file.Name, file.ContentType)
}

func uploadRelease(c fiber.Ctx) error {
	key := firstFilled(c.Query("key"), c.Get("X-Upload-Key"))
	name := firstFilled(c.Query("name"), c.Get("X-File-Name"))

	var body io.Reader = c.Request().BodyStream()
	if body == nil {
		body = bytes.NewReader(c.Body())
	}

	if form, formErr := c.FormFile("file"); formErr == nil {
		opened, openErr := form.Open()
		if openErr != nil {
			return releaseResult(c, openErr)
		}
		defer opened.Close()
		body = opened
		if name == "" {
			name = form.Filename
		}
	}

	file, err := releases.Upload(key, name, body)
	if err != nil {
		return releaseResult(c, err)
	}

	return c.Status(fiber.StatusCreated).JSON(file)
}

func releaseKey(c fiber.Ctx) error {
	key, err := releases.Key()
	if err != nil {
		return releaseResult(c, err)
	}

	return c.JSON(fiber.Map{"upload_key": key})
}

func rotateReleaseKey(c fiber.Ctx) error {
	key, err := releases.RotateKey()
	if err != nil {
		return releaseResult(c, err)
	}

	return c.JSON(fiber.Map{"upload_key": key})
}

type releaseTarget struct {
	ID string `json:"id"`
}

func deleteRelease(c fiber.Ctx) error {
	var body releaseTarget
	if err := c.Bind().JSON(&body); err != nil || body.ID == "" {
		return releaseError(c, fiber.StatusBadRequest, "invalid_body")
	}

	if err := releases.Delete(body.ID); err != nil {
		return releaseResult(c, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}
