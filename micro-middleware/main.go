package main

import (
	"crypto/tls"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
)

// Create a custom HTTP client with increased limits
var httpClient = &http.Client{
	Transport: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   300 * time.Second,
			KeepAlive: 300 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true},
	},
	Timeout: 300 * time.Second,
}

func main() {
	app := fiber.New(fiber.Config{
		BodyLimit: 200 * 1024 * 1024, // 100MB
	})

	// enable CORS
	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowMethods: "GET,POST,PUT,DELETE,OPTIONS",
	}))

	app.Get("/export/users", func(c *fiber.Ctx) error {
		// saveToFile := c.Query("save_to_file", "true") == "true"
		saveToFile := "true"
		if c.Query("save_to_file", "true") == "false" {
			saveToFile = "false"
		}
		log.Println("saveToFile", saveToFile)

		// request core stream with custom client
		coreResp, err := httpClient.Get("http://micro-core:4001/stream/users?batch=300")
		if err != nil {
			return c.Status(502).SendString("failed to contact core: " + err.Error())
		}

		// forward to filegen
		req, err := http.NewRequest("POST", "http://micro-filegen:4003/save/users?save_to_file="+saveToFile, coreResp.Body)
		req.ContentLength = -1 // This indicates that the length is unknown (streaming)
		if err != nil {
			coreResp.Body.Close()
			return c.Status(500).SendString(err.Error())
		}
		req.Header.Set("Content-Type", "application/x-ndjson")

		// Don't close the request body here, let the filegen service handle it
		req.Close = false

		resp, err := httpClient.Do(req)
		if err != nil {
			coreResp.Body.Close()
			return c.Status(502).SendString("failed to contact filegen: " + err.Error())
		}

		contentType := resp.Header.Get("Content-Type")

		// If it's a JSON response (save_to_file=true case), just forward it as JSON
		if contentType == "application/json" {
			defer coreResp.Body.Close()
			defer resp.Body.Close()

			var result map[string]interface{}
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				return c.Status(500).SendString("failed to decode response: " + err.Error())
			}
			return c.Status(resp.StatusCode).JSON(result)
		}

		// For file download (save_to_file=false case)
		c.Set("Content-Type", contentType)
		c.Set("Content-Disposition", resp.Header.Get("Content-Disposition"))

		// Create a pipe to stream the response
		pr, pw := io.Pipe()

		// Start a goroutine to copy the response body to the pipe writer
		go func() {
			defer coreResp.Body.Close()
			defer resp.Body.Close()
			defer pw.Close()

			// Use io.CopyBuffer for more efficient streaming
			buffer := make([]byte, 32*1024) // 32KB buffer
			_, err := io.CopyBuffer(pw, resp.Body, buffer)
			if err != nil {
				log.Printf("Error copying response: %v", err)
			}
		}()

		// Stream the response directly to the client
		return c.Status(resp.StatusCode).SendStream(pr)
	})

	app.Listen(":4002")
}
