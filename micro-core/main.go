package main

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/gofiber/fiber/v2"
	_ "github.com/lib/pq"
)

func main() {
	dbURL := os.Getenv("DB_URL")
	if dbURL == "" {
		dbURL = "postgres://user:pass@postgres:5432/appdb?sslmode=disable"
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		panic(err)
	}

	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(10)
	db.SetConnMaxLifetime(5 * time.Minute)

	app := fiber.New(fiber.Config{
		BodyLimit: 1024 * 1024 * 1024,
	})

	app.Get("/stream/users", func(c *fiber.Ctx) error {
		batch := c.QueryInt("batch", 3000)

		ctx, cancel := context.WithCancel(context.Background())

		// cancellation by client
		go func() {
			<-c.Context().Done()
			cancel()
		}()

		conn, err := db.Conn(ctx)
		if err != nil {
			return fiber.ErrInternalServerError
		}

		tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			conn.Close()
			return fiber.ErrInternalServerError
		}

		cursorName := fmt.Sprintf("data_cursor_%d", time.Now().UnixNano())
		query := "SELECT id, name, email FROM users ORDER BY id"

		// DECLARE cursor via transaction
		_, err = tx.ExecContext(ctx, fmt.Sprintf("DECLARE %s CURSOR FOR %s", cursorName, query))
		if err != nil {
			tx.Rollback()
			conn.Close()
			return c.Status(500).SendString("Failed to declare cursor")
		}

		c.Set("Content-Type", "application/x-ndjson")
		c.Set("Transfer-Encoding", "chunked")

		c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
			defer func() {
				// Close cursor
				_, _ = tx.ExecContext(context.Background(), fmt.Sprintf("CLOSE %s", cursorName))
				tx.Rollback()
				conn.Close()
			}()

			buf := bufio.NewWriterSize(w, 64*1024)
			defer buf.Flush()

			encoder := json.NewEncoder(buf)

			for {
				select {
				case <-ctx.Done():
					log.Println("Request cancelled")
					return
				default:
				}

				rows, err := tx.QueryContext(ctx, fmt.Sprintf("FETCH %d FROM %s", batch, cursorName))
				if err != nil {
					log.Printf("Error fetching rows: %v", err)
					return
				}

				cols, err := rows.Columns()
				if err != nil {
					rows.Close()
					return
				}

				vals := make([]interface{}, len(cols))
				ptrs := make([]interface{}, len(cols))
				for i := range vals {
					ptrs[i] = &vals[i]
				}

				count := 0

				for rows.Next() {
					if err := rows.Scan(ptrs...); err != nil {
						rows.Close()
						return
					}

					obj := map[string]interface{}{}
					for i, col := range cols {
						switch v := vals[i].(type) {
						case []byte:
							obj[col] = string(v)
						default:
							obj[col] = v
						}
					}

					if err := encoder.Encode(obj); err != nil {
						rows.Close()
						return
					}

					if buf.Buffered() > 32*1024 {
						buf.Flush()
					}

					count++
				}

				rows.Close()

				if count == 0 {
					// No more rows → commit
					if err := tx.Commit(); err != nil {
						log.Println("Commit failed:", err)
					}
					return
				}
			}
		})

		return nil
	})

	log.Fatal(app.Listen(":4001"))
}
