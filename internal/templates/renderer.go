package templates

import (
	"embed"
	"html/template"
	"io"
	"io/fs"
	"path/filepath"
	"strings"
	"time"
)

//go:embed *.html components/*.html
var templateFS embed.FS

var funcMap = template.FuncMap{
	"dict": func(pairs ...any) map[string]any {
		m := make(map[string]any)
		for i := 0; i < len(pairs)-1; i += 2 {
			if key, ok := pairs[i].(string); ok {
				m[key] = pairs[i+1]
			}
		}
		return m
	},
	"eq": func(a, b any) bool {
		return a == b
	},
	"imageName": func(path string) string {
		if path == "" {
			return ""
		}
		return filepath.Base(path)
	},
	"contains": strings.Contains,
	"int": func(v any) int {
		switch val := v.(type) {
		case int:
			return val
		case int64:
			return int(val)
		case time.Month:
			return int(val)
		default:
			return 0
		}
	},
}

type Renderer struct {
	templates *template.Template
}

func New() (*Renderer, error) {
	tmpl := template.New("").Funcs(funcMap)

	err := fs.WalkDir(templateFS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".html" {
			return nil
		}

		content, err := templateFS.ReadFile(path)
		if err != nil {
			return err
		}

		_, err = tmpl.Parse(string(content))
		return err
	})
	if err != nil {
		return nil, err
	}

	return &Renderer{templates: tmpl}, nil
}

func (r *Renderer) Render(w io.Writer, name string, data any) error {
	return r.templates.ExecuteTemplate(w, name, data)
}

func (r *Renderer) HasTemplate(name string) bool {
	return r.templates.Lookup(name) != nil
}

func (r *Renderer) ListTemplates() []string {
	var names []string
	for _, t := range r.templates.Templates() {
		if t.Name() != "" {
			names = append(names, t.Name())
		}
	}
	return names
}
