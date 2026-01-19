package templates

import (
	"bytes"
	"strings"
	"testing"
)

func TestNew(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}
	if r == nil {
		t.Fatal("Renderer is nil")
	}
}

func TestHasTemplate(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	tests := []struct {
		name   string
		exists bool
	}{
		{"base", true},
		{"login", true},
		{"button-primary", true},
		{"button-secondary", true},
		{"button-danger", true},
		{"card", true},
		{"card-simple", true},
		{"card-clickable", true},
		{"input", true},
		{"textarea", true},
		{"select", true},
		{"checkbox", true},
		{"status-badge", true},
		{"status-badge-large", true},
		{"platform-badge", true},
		{"copy-button", true},
		{"copy-button-icon-only", true},
		{"copy-script", true},
		{"nonexistent", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := r.HasTemplate(tt.name)
			if got != tt.exists {
				t.Errorf("HasTemplate(%q) = %v, want %v", tt.name, got, tt.exists)
			}
		})
	}
}

func TestRenderBase(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	var buf bytes.Buffer
	err = r.Render(&buf, "base", nil)
	if err != nil {
		t.Fatalf("Failed to render base: %v", err)
	}

	output := buf.String()

	checks := []string{
		"<!DOCTYPE html>",
		`<html lang="en"`,
		`name="color-scheme" content="dark"`,
		"/static/css/output.css",
		"htmx.org",
		"INKRUNNER",
		"Dashboard",
		"New Article",
		"Settings",
		"Logout",
		"coredatalabs.com",
	}

	for _, check := range checks {
		if !strings.Contains(output, check) {
			t.Errorf("Base template missing: %q", check)
		}
	}
}

func TestRenderLogin(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	var buf bytes.Buffer
	err = r.Render(&buf, "login", map[string]any{})
	if err != nil {
		t.Fatalf("Failed to render login: %v", err)
	}

	output := buf.String()

	checks := []string{
		"<!DOCTYPE html>",
		"Login - INKRUNNER",
		`type="text"`,
		`name="username"`,
		`type="password"`,
		`name="password"`,
		`type="submit"`,
		"terminal-input",
		"terminal-btn-primary",
	}

	for _, check := range checks {
		if !strings.Contains(output, check) {
			t.Errorf("Login template missing: %q", check)
		}
	}
}

func TestRenderLoginWithError(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	var buf bytes.Buffer
	data := map[string]any{
		"Error": "Invalid credentials",
	}
	err = r.Render(&buf, "login", data)
	if err != nil {
		t.Fatalf("Failed to render login with error: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "Invalid credentials") {
		t.Error("Login template should show error message")
	}
}

func TestRenderStatusBadge(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	tests := []struct {
		status   string
		contains string
	}{
		{"draft", "Draft"},
		{"ready", "Ready"},
		{"published", "Published"},
	}

	for _, tt := range tests {
		t.Run(tt.status, func(t *testing.T) {
			var buf bytes.Buffer
			data := map[string]any{"Status": tt.status}
			err := r.Render(&buf, "status-badge", data)
			if err != nil {
				t.Fatalf("Failed to render status-badge: %v", err)
			}
			if !strings.Contains(buf.String(), tt.contains) {
				t.Errorf("Status badge for %q should contain %q", tt.status, tt.contains)
			}
		})
	}
}

func TestRenderPlatformBadge(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	tests := []struct {
		platform string
		contains string
	}{
		{"twitter", "Twitter"},
		{"linkedin", "LinkedIn"},
		{"medium", "Medium"},
		{"website", "Website"},
	}

	for _, tt := range tests {
		t.Run(tt.platform, func(t *testing.T) {
			var buf bytes.Buffer
			data := map[string]any{"Platform": tt.platform}
			err := r.Render(&buf, "platform-badge", data)
			if err != nil {
				t.Fatalf("Failed to render platform-badge: %v", err)
			}
			if !strings.Contains(buf.String(), tt.contains) {
				t.Errorf("Platform badge for %q should contain %q", tt.platform, tt.contains)
			}
		})
	}
}

func TestRenderCopyButton(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	var buf bytes.Buffer
	data := map[string]any{
		"TargetID": "content-area",
		"Text":     "Copy Content",
	}
	err = r.Render(&buf, "copy-button", data)
	if err != nil {
		t.Fatalf("Failed to render copy-button: %v", err)
	}

	output := buf.String()
	if !strings.Contains(output, "content-area") {
		t.Error("Copy button should contain target ID")
	}
	if !strings.Contains(output, "Copy Content") {
		t.Error("Copy button should contain custom text")
	}
	if !strings.Contains(output, "copyToClipboard") {
		t.Error("Copy button should have onclick handler")
	}
}

func TestRenderCopyScript(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	var buf bytes.Buffer
	err = r.Render(&buf, "copy-script", nil)
	if err != nil {
		t.Fatalf("Failed to render copy-script: %v", err)
	}

	output := buf.String()
	checks := []string{
		"<script>",
		"copyToClipboard",
		"navigator.clipboard.writeText",
		"showCopySuccess",
		"</script>",
	}

	for _, check := range checks {
		if !strings.Contains(output, check) {
			t.Errorf("Copy script should contain: %q", check)
		}
	}
}

func TestRenderFormInput(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	var buf bytes.Buffer
	data := map[string]any{
		"ID":          "email",
		"Name":        "email",
		"Label":       "Email Address",
		"Type":        "email",
		"Placeholder": "you@example.com",
		"Required":    true,
	}
	err = r.Render(&buf, "input", data)
	if err != nil {
		t.Fatalf("Failed to render input: %v", err)
	}

	output := buf.String()
	checks := []string{
		`id="email"`,
		`name="email"`,
		"Email Address",
		`type="email"`,
		`placeholder="you@example.com"`,
		"required",
		"terminal-input",
	}

	for _, check := range checks {
		if !strings.Contains(output, check) {
			t.Errorf("Input should contain: %q", check)
		}
	}
}

func TestListTemplates(t *testing.T) {
	r, err := New()
	if err != nil {
		t.Fatalf("Failed to create renderer: %v", err)
	}

	templates := r.ListTemplates()
	if len(templates) == 0 {
		t.Error("Should have loaded templates")
	}

	expected := []string{
		"base",
		"login",
		"button-primary",
		"card",
		"input",
		"status-badge",
		"copy-button",
	}

	for _, name := range expected {
		found := false
		for _, tmpl := range templates {
			if tmpl == name {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Expected template %q not found in list", name)
		}
	}
}
