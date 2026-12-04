package main

import (
	"fmt"
	"home-v4/backend/routes"
	domainpage "home-v4/backend/routes/domain_page"
	"home-v4/backend/services"
	"log"
	"os"

	"github.com/gofiber/fiber/v3"
)

func health(c fiber.Ctx) error {
	return c.SendStatus(200)
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		fmt.Println("> Running backup port 8080!")
		port = "8080"
	}

	app := fiber.New(fiber.Config{StreamRequestBody: true})

	err := services.Setup()
	if err != nil {
		panic("Setup failed with error: " + err.Error())
	}

	app.Use(routes.PagesHTTP)
	app.Use(routes.GitHTTP)

	// a public file is meant to be handed to someone, so it has a short link
	// of its own next to the api path
	app.Get(domainpage.PublicFilePath+"/:id", domainpage.DownloadPublicFile)
	app.Get(domainpage.PublicFilePath+"/:id/:name", domainpage.DownloadPublicFile)

	api := app.Group("/api")
	api.Get("/health", health)
	routes.CollectRoutes(api)

	log.Fatal(app.Listen(":" + port))
}
