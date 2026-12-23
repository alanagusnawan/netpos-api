package handler

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/rs/zerolog/log"
)

const maxSQLImportBytes = 50 * 1024 * 1024 // 50 MB

type DatabaseHandler struct {
	dbURL string
}

func NewDatabaseHandler(dbURL string) *DatabaseHandler {
	return &DatabaseHandler{dbURL: dbURL}
}

// ExportSQL exports the entire PostgreSQL database as a .sql file.
func (h *DatabaseHandler) ExportSQL(c *fiber.Ctx) error {
	if h.dbURL == "" {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "DATABASE_URL is not configured",
		})
	}

	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("kasir_export_%d.sql", time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	cmd := exec.Command("pg_dump", "--no-owner", "--no-acl", "-f", tmpFile, h.dbURL)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Error().Err(err).Str("output", string(out)).Msg("pg_dump failed")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal mengekspor database",
		})
	}

	filename := fmt.Sprintf("kasir_backup_%s.sql", time.Now().Format("20060102_150405"))
	c.Set("Content-Type", "application/sql")
	c.Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", filename))
	return c.SendFile(tmpFile)
}

// ImportSQL imports any .sql file into PostgreSQL.
func (h *DatabaseHandler) ImportSQL(c *fiber.Ctx) error {
	if h.dbURL == "" {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "DATABASE_URL is not configured",
		})
	}

	fileHeader, err := c.FormFile("file")
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "File .sql wajib diunggah dengan field 'file'",
		})
	}

	if fileHeader.Size > maxSQLImportBytes {
		return c.Status(fiber.StatusRequestEntityTooLarge).JSON(fiber.Map{
			"error": "Ukuran file .sql maksimal 50MB",
		})
	}

	if !strings.HasSuffix(strings.ToLower(fileHeader.Filename), ".sql") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "Format file harus .sql",
		})
	}

	tmpFile := filepath.Join(os.TempDir(), fmt.Sprintf("kasir_import_%d.sql", time.Now().UnixNano()))
	defer os.Remove(tmpFile)

	if err := c.SaveFile(fileHeader, tmpFile); err != nil {
		log.Error().Err(err).Msg("failed to save uploaded sql file")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal menyimpan file sementara",
		})
	}

	cmd := exec.Command("psql", h.dbURL, "-v", "ON_ERROR_STOP=0", "-f", tmpFile)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Error().Err(err).Str("output", string(out)).Msg("psql import failed")
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "Gagal menjalankan import SQL",
		})
	}

	return c.JSON(fiber.Map{
		"status":  "ok",
		"message": "Import SQL berhasil",
	})
}
