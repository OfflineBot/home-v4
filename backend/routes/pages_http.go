package routes

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"

	"home-v4/backend/services/domain_page/pages"

	"github.com/gofiber/fiber/v3"
)

const (
	pagesLabel = "pages."
	// the same pages under the main host, so a published site needs no second
	// DNS name and no wildcard certificate of its own
	pagesPrefix = "/page/"
)

func PagesHTTP(c fiber.Ctx) error {
	onHost := isPagesHost(c.Host())
	if !onHost && !strings.HasPrefix(c.Path(), pagesPrefix) {
		return c.Next()
	}

	base := pagesPrefix
	if onHost {
		base = "/"
	}

	c.Set(fiber.HeaderXContentTypeOptions, "nosniff")
	c.Set(fiber.HeaderReferrerPolicy, "strict-origin-when-cross-origin")

	if c.Method() != fiber.MethodGet && c.Method() != fiber.MethodHead {
		c.Set(fiber.HeaderAllow, "GET, HEAD")
		return c.Status(fiber.StatusMethodNotAllowed).SendString("Method not allowed\n")
	}

	trimmed := strings.TrimPrefix(c.Path(), base)
	slug, rest, hasSlash := strings.Cut(trimmed, "/")
	if slug == "" {
		return c.Status(fiber.StatusNotFound).SendString("Page not found\n")
	}
	if !hasSlash {
		target := base + slug + "/"
		if query := string(c.Request().URI().QueryString()); query != "" {
			target += "?" + query
		}
		return c.Redirect().Status(fiber.StatusMovedPermanently).To(target)
	}

	asset, err := pages.Resolve(slug, rest)
	switch {
	case errors.Is(err, pages.ErrNotFound):
		return c.Status(fiber.StatusNotFound).SendString("Page not found\n")
	case err != nil:
		slog.Warn("pages: serving failed", "page", slug, "err", err)
		return c.Status(fiber.StatusInternalServerError).SendString("Internal error\n")
	}

	if asset.Redirect != "" {
		// Resolve writes the target as it would look on the pages host
		return c.Redirect().Status(fiber.StatusMovedPermanently).
			To(strings.TrimSuffix(base, "/") + asset.Redirect)
	}

	c.Set(fiber.HeaderContentType, asset.ContentType)
	c.Set(fiber.HeaderCacheControl, "no-cache")
	c.Set(fiber.HeaderETag, asset.ETag)
	if !asset.Modified.IsZero() {
		c.Set(fiber.HeaderLastModified, asset.Modified.UTC().Format(http.TimeFormat))
	}

	if asset.Status == fiber.StatusOK && c.Get(fiber.HeaderIfNoneMatch) == asset.ETag {
		asset.Body.Close()
		return c.SendStatus(fiber.StatusNotModified)
	}

	c.Status(asset.Status)
	if c.Method() == fiber.MethodHead {
		asset.Body.Close()
		c.Set(fiber.HeaderContentLength, strconv.FormatInt(asset.Size, 10))
		return nil
	}

	return c.SendStream(asset.Body, int(asset.Size))
}

func isPagesHost(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}

	return strings.HasPrefix(strings.ToLower(host), pagesLabel)
}
