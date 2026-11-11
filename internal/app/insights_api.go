package app

import (
	"os"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"thynote/internal/telemetry"
)

type InsightsAPI struct{ a *App }

func (i *InsightsAPI) Report(days int) (telemetry.Report, error) {
	return i.a.reports.Build(i.a.ctx, days)
}

// Export writes the report as Markdown or JSON wherever the user picks.
func (i *InsightsAPI) Export(days int, format string) (string, error) {
	r, err := i.a.reports.Build(i.a.ctx, days)
	if err != nil {
		return "", err
	}
	ext, content := ".md", r.Markdown()
	if format == "json" {
		ext, content = ".json", mustJSON(r)
	}
	path, err := runtime.SaveFileDialog(i.a.ctx, runtime.SaveDialogOptions{
		Title:           "Export report",
		DefaultFilename: "thynote-report-" + time.Now().Format("2006-01-02") + ext,
	})
	if err != nil || path == "" {
		return "", err
	}
	return path, os.WriteFile(path, []byte(content), 0o644)
}
