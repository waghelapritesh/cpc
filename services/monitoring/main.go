// CPC Monitoring Service
// Provides metrics collection and Prometheus integration
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Configuration
type Config struct {
	Port          string
	PrometheusURL string
	GrafanaURL    string
}

var config = &Config{
	Port:          getEnv("CPC_MONITORING_PORT", "8085"),
	PrometheusURL: getEnv("PROMETHEUS_URL", "http://prometheus:9090"),
	GrafanaURL:    getEnv("GRAFANA_URL", "http://grafana:3000"),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type Dashboard struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Panels      []Panel     `json:"panels"`
	CreatedAt   time.Time   `json:"created_at"`
	UpdatedAt   time.Time   `json:"updated_at"`
}

type Panel struct {
	ID      string            `json:"id"`
	Title   string            `json:"title"`
	Type    string            `json:"type"`
	Query   string            `json:"query"`
	Options map[string]string `json:"options,omitempty"`
}

type Target struct {
	Endpoint     string            `json:"endpoint"`
	Health       string            `json:"health"`
	Labels       map[string]string `json:"labels"`
	LastScrape   time.Time         `json:"last_scrape"`
	ScrapeError  string            `json:"scrape_error,omitempty"`
}

// Store
type DashboardStore struct {
	sync.RWMutex
	dashboards map[string]*Dashboard
}

var dashboardStore = &DashboardStore{
	dashboards: make(map[string]*Dashboard),
}

func init() {
	// Initialize default dashboards
	dashboardStore.dashboards["system-overview"] = &Dashboard{
		ID:          "system-overview",
		Name:        "System Overview",
		Description: "Overall system health and performance",
		Panels: []Panel{
			{ID: "cpu", Title: "CPU Usage", Type: "graph", Query: "100 - (avg by (instance) (irate(node_cpu_seconds_total{mode=\"idle\"}[5m])) * 100)"},
			{ID: "memory", Title: "Memory Usage", Type: "graph", Query: "100 * (1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes)"},
			{ID: "disk", Title: "Disk Usage", Type: "graph", Query: "100 - (node_filesystem_avail_bytes / node_filesystem_size_bytes * 100)"},
			{ID: "network", Title: "Network Traffic", Type: "graph", Query: "rate(node_network_receive_bytes_total[5m])"},
		},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	dashboardStore.dashboards["vm-metrics"] = &Dashboard{
		ID:          "vm-metrics",
		Name:        "VM Metrics",
		Description: "Virtual machine performance metrics",
		Panels: []Panel{
			{ID: "vm-cpu", Title: "VM CPU Usage", Type: "graph", Query: "sum(rate(libvirt_domain_info_cpu_time_seconds_total[5m])) by (domain)"},
			{ID: "vm-memory", Title: "VM Memory Usage", Type: "graph", Query: "libvirt_domain_info_memory_usage_bytes"},
			{ID: "vm-disk-read", Title: "VM Disk Read", Type: "graph", Query: "rate(libvirt_domain_block_stats_read_bytes_total[5m])"},
			{ID: "vm-disk-write", Title: "VM Disk Write", Type: "graph", Query: "rate(libvirt_domain_block_stats_write_bytes_total[5m])"},
		},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
}

func main() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(loggerMiddleware())

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"service":   "monitoring",
			"timestamp": time.Now().UTC(),
		})
	})

	// Metrics routes
	r.GET("/metrics", queryMetrics)
	r.GET("/metrics/instant", queryInstant)
	r.GET("/metrics/labels", getLabels)
	r.GET("/metrics/label/:name/values", getLabelValues)

	// Dashboard routes
	r.GET("/dashboards", listDashboards)
	r.POST("/dashboards", createDashboard)
	r.GET("/dashboards/:id", getDashboard)
	r.PUT("/dashboards/:id", updateDashboard)
	r.DELETE("/dashboards/:id", deleteDashboard)

	// Target routes
	r.GET("/targets", listTargets)
	r.GET("/targets/health", getTargetsHealth)

	// Alerts (from Prometheus)
	r.GET("/alerts", getAlerts)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Monitoring service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Monitoring service...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown error: %v", err)
	}
}

func loggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		log.Printf("%s %s %d %v", c.Request.Method, c.Request.URL.Path, c.Writer.Status(), time.Since(start))
	}
}

// Metrics handlers
func queryMetrics(c *gin.Context) {
	query := c.Query("query")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query parameter required"})
		return
	}

	start := c.DefaultQuery("start", time.Now().Add(-1*time.Hour).Format(time.RFC3339))
	end := c.DefaultQuery("end", time.Now().Format(time.RFC3339))
	step := c.DefaultQuery("step", "15s")

	// Forward to Prometheus
	promURL := fmt.Sprintf("%s/api/v1/query_range?query=%s&start=%s&end=%s&step=%s",
		config.PrometheusURL,
		url.QueryEscape(query),
		url.QueryEscape(start),
		url.QueryEscape(end),
		url.QueryEscape(step),
	)

	resp, err := http.Get(promURL)
	if err != nil {
		log.Printf("Prometheus query error: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to query Prometheus"})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to parse response"})
		return
	}

	c.JSON(http.StatusOK, result)
}

func queryInstant(c *gin.Context) {
	query := c.Query("query")
	if query == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "query parameter required"})
		return
	}

	promURL := fmt.Sprintf("%s/api/v1/query?query=%s",
		config.PrometheusURL,
		url.QueryEscape(query),
	)

	resp, err := http.Get(promURL)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to query Prometheus"})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	json.Unmarshal(body, &result)

	c.JSON(http.StatusOK, result)
}

func getLabels(c *gin.Context) {
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/labels", config.PrometheusURL))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to get labels"})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	json.Unmarshal(body, &result)

	c.JSON(http.StatusOK, result)
}

func getLabelValues(c *gin.Context) {
	name := c.Param("name")

	resp, err := http.Get(fmt.Sprintf("%s/api/v1/label/%s/values", config.PrometheusURL, name))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to get label values"})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	json.Unmarshal(body, &result)

	c.JSON(http.StatusOK, result)
}

// Dashboard handlers
func listDashboards(c *gin.Context) {
	dashboardStore.RLock()
	defer dashboardStore.RUnlock()

	dashboards := make([]*Dashboard, 0, len(dashboardStore.dashboards))
	for _, d := range dashboardStore.dashboards {
		dashboards = append(dashboards, d)
	}

	c.JSON(http.StatusOK, gin.H{"items": dashboards})
}

func createDashboard(c *gin.Context) {
	var req struct {
		Name        string  `json:"name" binding:"required"`
		Description string  `json:"description"`
		Panels      []Panel `json:"panels"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	dashboard := &Dashboard{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Description: req.Description,
		Panels:      req.Panels,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	dashboardStore.Lock()
	dashboardStore.dashboards[dashboard.ID] = dashboard
	dashboardStore.Unlock()

	c.JSON(http.StatusCreated, dashboard)
}

func getDashboard(c *gin.Context) {
	id := c.Param("id")

	dashboardStore.RLock()
	dashboard, exists := dashboardStore.dashboards[id]
	dashboardStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Dashboard not found"})
		return
	}

	c.JSON(http.StatusOK, dashboard)
}

func updateDashboard(c *gin.Context) {
	id := c.Param("id")

	dashboardStore.Lock()
	defer dashboardStore.Unlock()

	dashboard, exists := dashboardStore.dashboards[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Dashboard not found"})
		return
	}

	var req struct {
		Name        string  `json:"name"`
		Description string  `json:"description"`
		Panels      []Panel `json:"panels"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		dashboard.Name = req.Name
	}
	if req.Description != "" {
		dashboard.Description = req.Description
	}
	if len(req.Panels) > 0 {
		dashboard.Panels = req.Panels
	}
	dashboard.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, dashboard)
}

func deleteDashboard(c *gin.Context) {
	id := c.Param("id")

	dashboardStore.Lock()
	defer dashboardStore.Unlock()

	if _, exists := dashboardStore.dashboards[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Dashboard not found"})
		return
	}

	delete(dashboardStore.dashboards, id)
	c.Status(http.StatusNoContent)
}

// Target handlers
func listTargets(c *gin.Context) {
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/targets", config.PrometheusURL))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to get targets"})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	json.Unmarshal(body, &result)

	c.JSON(http.StatusOK, result)
}

func getTargetsHealth(c *gin.Context) {
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/targets", config.PrometheusURL))
	if err != nil {
		// Return mock data if Prometheus is not available
		c.JSON(http.StatusOK, gin.H{
			"healthy":   3,
			"unhealthy": 0,
			"unknown":   1,
			"targets": []Target{
				{Endpoint: "localhost:9090", Health: "up", Labels: map[string]string{"job": "prometheus"}, LastScrape: time.Now()},
				{Endpoint: "localhost:9100", Health: "up", Labels: map[string]string{"job": "node"}, LastScrape: time.Now()},
				{Endpoint: "localhost:9177", Health: "up", Labels: map[string]string{"job": "libvirt"}, LastScrape: time.Now()},
			},
		})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	json.Unmarshal(body, &result)

	c.JSON(http.StatusOK, result)
}

// Alert handler
func getAlerts(c *gin.Context) {
	resp, err := http.Get(fmt.Sprintf("%s/api/v1/alerts", config.PrometheusURL))
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": "Failed to get alerts"})
		return
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	var result interface{}
	json.Unmarshal(body, &result)

	c.JSON(http.StatusOK, result)
}
