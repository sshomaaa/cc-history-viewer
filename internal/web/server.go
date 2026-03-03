package web

import (
	"embed"
	"fmt"
	"html/template"
	"net/http"
)

//go:embed templates/*.html
var templateFS embed.FS

var templates *template.Template

// formatNumber formats a number with K/M suffix for display
func formatNumber(n int64) string {
	if n >= 1_000_000 {
		return fmt.Sprintf("%.1fM", float64(n)/1_000_000)
	}
	if n >= 1_000 {
		return fmt.Sprintf("%.1fK", float64(n)/1_000)
	}
	return fmt.Sprintf("%d", n)
}

func init() {
	funcMap := template.FuncMap{
		"formatNumber": formatNumber,
	}
	templates = template.Must(template.New("").Funcs(funcMap).ParseFS(templateFS, "templates/*.html"))
}

// Serve starts the web server
func Serve(port int) error {
	http.HandleFunc("/", handleIndex)
	http.HandleFunc("/session/", handleSession)

	addr := fmt.Sprintf(":%d", port)
	fmt.Printf("Starting server at http://localhost%s\n", addr)
	return http.ListenAndServe(addr, nil)
}
