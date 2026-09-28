package bot

import (
	"embed"
	"text/template"
)

//go:embed templates/*.txt
var fs embed.FS

var Templates *template.Template

func init() {
	Templates = template.Must(template.ParseFS(fs, "templates/*.txt"))
}
