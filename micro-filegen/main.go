package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type User struct {
	ID    int    `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

func main() {
	app := fiber.New(fiber.Config{
		BodyLimit: 200 * 1024 * 1024, // 100MB
	})

	app.Post("/save/users", func(c *fiber.Ctx) error {
		// Get query parameter to determine if we should save to file or return CSV directly
		saveToFile := c.Query("save_to_file", "true") == "true"
		log.Println("saveToFile", saveToFile)

		// Create a buffer to hold the CSV data
		var buf bytes.Buffer
		writer := csv.NewWriter(&buf)

		// Write CSV header
		if err := writer.Write([]string{"id", "name", "email"}); err != nil {
			return c.Status(500).JSON(fiber.Map{"error": err.Error()})
		}

		// Process the request body
		scanner := bufio.NewScanner(bytes.NewReader(c.Body()))
		for scanner.Scan() {
			line := scanner.Bytes()
			var u User
			if err := json.Unmarshal(line, &u); err != nil {
				// skip malformed
				continue
			}
			if err := writer.Write([]string{fmt.Sprint(u.ID), ExcelSafe(u.Name), ExcelSafe(u.Email)}); err != nil {
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}
		}
		writer.Flush()

		if saveToFile {
			// Save to file
			folder := "storage"
			if err := os.MkdirAll(folder, 0o777); err != nil {
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}

			filename := fmt.Sprintf("%s/users_%d.csv", folder, time.Now().Unix())
			if err := os.WriteFile(filename, buf.Bytes(), 0o644); err != nil {
				return c.Status(500).JSON(fiber.Map{"error": err.Error()})
			}

			return c.JSON(fiber.Map{
				"status":   "done",
				"filename": filename,
				"message":  "File saved successfully",
			})
		}

		// Return CSV content directly
		c.Set("Content-Type", "text/csv")
		c.Set("Content-Disposition", "attachment; filename=users.csv")
		return c.Send(buf.Bytes())
	})

	app.Listen(":4003")
}

func ExcelSafe(v interface{}) string {
	s := fmt.Sprintf("%v", v)

	// Jika mengandung spasi + angka → jadikan formula text
	if strings.Contains(s, " ") {
		return fmt.Sprintf(`="%s"`, s)
	}

	return s
}
