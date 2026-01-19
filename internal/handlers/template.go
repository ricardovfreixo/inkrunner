package handlers

import (
	"html/template"
	"path/filepath"
	"strings"
	"time"
)

func LoadTemplates(templatesDir string) (*template.Template, error) {
	funcMap := template.FuncMap{
		"dict": func(values ...interface{}) map[string]interface{} {
			if len(values)%2 != 0 {
				return nil
			}
			d := make(map[string]interface{}, len(values)/2)
			for i := 0; i < len(values); i += 2 {
				key, ok := values[i].(string)
				if !ok {
					continue
				}
				d[key] = values[i+1]
			}
			return d
		},
		"imageName": func(path string) string {
			if path == "" {
				return ""
			}
			return filepath.Base(path)
		},
		"contains": strings.Contains,
		"int": func(v interface{}) int {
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

	patterns := []string{
		filepath.Join(templatesDir, "*.html"),
		filepath.Join(templatesDir, "components", "*.html"),
	}

	t := template.New("").Funcs(funcMap)

	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			_, err := t.ParseFiles(match)
			if err != nil {
				return nil, err
			}
		}
	}

	return t, nil
}
