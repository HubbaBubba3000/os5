package main

import (
	"database/sql"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	_ "modernc.org/sqlite"
)

const (
	appVersion    = "1.0"
	defaultAppNam = "My Notes"
	maxBodyBytes  = 16 * 1024
)

var (
	appName = envOr("APP_NAME", defaultAppNam)
	dataDir = envOr("DATA_DIR", "/app/data")
	dbPath  = filepath.Join(dataDir, "notes.db")
	db      *sql.DB
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func hostname() string {
	h, _ := os.Hostname()
	return h
}

var page = template.Must(template.New("index").Parse(`<!doctype html>
<html lang="ru">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>{{ .Name }}</title>
  <style>
    body { font: 16px system-ui, sans-serif; max-width: 720px;
           margin: 40px auto; padding: 0 16px; background: #f5f7fa; }
    main { background: white; padding: 24px; border-radius: 12px; }
    input { padding: 10px; width: min(65%, 400px); }
    button { padding: 8px 12px; cursor: pointer; }
    li { margin: 12px 0; overflow-wrap: anywhere; }
    li form { display: inline; margin-left: 12px; }
    footer { border-top: 1px solid #ddd; margin-top: 24px;
             padding-top: 12px; color: #555; font-size: 14px; }
  </style>
</head>
<body><main>
  <h1>{{ .Name }}</h1>
  <form method="post" action="/notes">
    <input name="text" placeholder="Введите заметку" required maxlength="500">
    <button type="submit">Добавить</button>
  </form>
  <ul>
  {{ range .Notes }}
    <li>{{ .Text }}
      <form method="post" action="/notes/{{ .ID }}/delete">
        <button type="submit">Удалить</button>
      </form>
    </li>
  {{ else }}
    <li>Заметок пока нет.</li>
  {{ end }}
  </ul>
  <footer>
    <div>Version: {{ .Version }}</div>
    <div>Hostname: {{ .Hostname }}</div>
    <div>Database: {{ .DBPath }}</div>
    <div><a href="/health">Health check</a></div>
  </footer>
</main></body>
</html>`))

type note struct {
	ID   int64
	Text string
}

type pageData struct {
	Name, Version, Hostname, DBPath string
	Notes                           []note
}

func initDB() error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	var err error
	db, err = sql.Open("sqlite", dbPath)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1) // sqlite: один писатель
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS notes (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		text TEXT NOT NULL)`)
	return err
}

func loggingMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("%s %s %d %s", c.Request.Method, c.Request.URL.Path,
			c.Writer.Status(), time.Since(start).Round(time.Microsecond))
	}
}

func index(c *gin.Context) {
	rows, err := db.Query("SELECT id, text FROM notes ORDER BY id DESC")
	if err != nil {
		c.String(http.StatusInternalServerError, "Database error")
		return
	}
	defer rows.Close()

	var notes []note
	for rows.Next() {
		var n note
		if err := rows.Scan(&n.ID, &n.Text); err != nil {
			c.String(http.StatusInternalServerError, "Database error")
			return
		}
		notes = append(notes, n)
	}
	if notes == nil {
		notes = []note{}
	}
	c.Header("Content-Type", "text/html; charset=utf-8")
	page.Execute(c.Writer, pageData{appName, appVersion, hostname(), dbPath, notes})
}

func addNote(c *gin.Context) {
	if err := c.Request.ParseForm(); err != nil {
		c.String(http.StatusBadRequest, "Invalid note")
		return
	}
	trimmed := strings.TrimSpace(c.PostForm("text"))
	if trimmed == "" || len(trimmed) > 500 {
		c.String(http.StatusBadRequest, "Invalid note")
		return
	}
	if _, err := db.Exec("INSERT INTO notes (text) VALUES (?)", trimmed); err != nil {
		c.String(http.StatusInternalServerError, "Database error")
		return
	}
	c.Redirect(http.StatusSeeOther, "/")
}

func deleteNote(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.String(http.StatusBadRequest, "Invalid id")
		return
	}
	if _, err := db.Exec("DELETE FROM notes WHERE id = ?", id); err != nil {
		c.String(http.StatusInternalServerError, "Database error")
		return
	}
	c.Redirect(http.StatusSeeOther, "/")
}

func health(c *gin.Context) {
	var count int
	if err := db.QueryRow("SELECT COUNT(*) FROM notes").Scan(&count); err != nil {
		log.Printf("Database health check failed: %v", err)
		c.JSON(http.StatusServiceUnavailable, gin.H{"status": "error", "version": appVersion})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"status":   "ok",
		"version":  appVersion,
		"hostname": hostname(),
	})
}

func main() {
	if err := initDB(); err != nil {
		log.Fatalf("init db: %v", err)
	}
	defer db.Close()

	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery(), loggingMiddleware())
	r.MaxMultipartMemory = maxBodyBytes
	r.GET("/", index)
	r.POST("/notes", addNote)
	r.POST("/notes/:id/delete", deleteNote)
	r.GET("/health", health)

	log.Printf("Starting %s v%s; database=%s", appName, appVersion, dbPath)
	if err := r.Run("0.0.0.0:8000"); err != nil {
		log.Fatal(err)
	}
}
