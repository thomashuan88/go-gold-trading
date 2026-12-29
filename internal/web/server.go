package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"go-gold-trading/internal/model"
	"go-gold-trading/internal/store"
)

//go:embed templates/dashboard.html static/style.css static/app.js
var assets embed.FS

type Dashboard struct {
	store *store.Store
	log   *slog.Logger
	tmpl  *template.Template
	loc   *time.Location
	mux   *http.ServeMux
}

func New(st *store.Store, log *slog.Logger) (*Dashboard, error) {
	loc, err := time.LoadLocation("Asia/Kuala_Lumpur")
	if err != nil {
		loc = time.UTC
	}
	tmpl, err := template.ParseFS(assets, "templates/dashboard.html")
	if err != nil {
		return nil, fmt.Errorf("parsing dashboard template: %w", err)
	}
	staticFS, err := fs.Sub(assets, "static")
	if err != nil {
		return nil, fmt.Errorf("preparing static assets: %w", err)
	}
	d := &Dashboard{
		store: st,
		log:   log,
		tmpl:  tmpl,
		loc:   loc,
		mux:   http.NewServeMux(),
	}
	d.mux.HandleFunc("/", d.handleDashboard)
	d.mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	d.mux.HandleFunc("/healthz", d.handleHealth)
	d.mux.HandleFunc("/favicon.ico", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	return d, nil
}

func (d *Dashboard) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	d.mux.ServeHTTP(w, r)
}

func (d *Dashboard) handleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = fmt.Fprintf(w, `{"status":"ok","service":"gold-dashboard","time":%q}`, time.Now().In(d.loc).Format(time.RFC3339))
}

func (d *Dashboard) handleDashboard(w http.ResponseWriter, r *http.Request) {
	days := parseDays(r.URL.Query().Get("days"))
	ctx := r.Context()

	latest, err := d.store.LatestAnalysis(ctx)
	if err != nil {
		d.log.Error("dashboard: loading latest analysis failed", "error", err)
		http.Error(w, "讀取資料庫失敗，請確認每日收集作業是否已建立資料表。", http.StatusInternalServerError)
		return
	}

	var analyses []model.AnalysisRecord
	if latest != nil {
		since := latest.AnalysisDate.AddDate(0, 0, -days)
		analyses, err = d.store.AnalysesSince(ctx, since)
		if err != nil {
			d.log.Error("dashboard: loading analysis history failed", "error", err)
			http.Error(w, "讀取分析歷史失敗，請稍後再試。", http.StatusInternalServerError)
			return
		}
	}

	stats, err := d.store.Stats(ctx)
	if err != nil {
		d.log.Warn("dashboard: loading database stats failed", "error", err)
		stats = nil
	}

	data := buildPageData(latest, analyses, stats, days, d.loc)
	var buf bytes.Buffer
	if err := d.tmpl.ExecuteTemplate(&buf, "dashboard.html", data); err != nil {
		d.log.Error("dashboard: rendering template failed", "error", err)
		http.Error(w, "頁面產生失敗，請稍後再試。", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Language", "zh-Hant")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func parseDays(raw string) int {
	days, err := strconv.Atoi(raw)
	if err != nil {
		return 180
	}
	switch days {
	case 90, 180, 365, 730:
		return days
	default:
		return 180
	}
}
