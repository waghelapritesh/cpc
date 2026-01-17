// CPC VAPT Service
// Vulnerability Assessment and Penetration Testing with OpenVAS integration
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sort"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Configuration
type Config struct {
	Port        string
	OpenVASURL  string
	OpenVASUser string
	OpenVASPass string
}

var config = &Config{
	Port:        getEnv("CPC_VAPT_PORT", "8088"),
	OpenVASURL:  getEnv("OPENVAS_URL", "https://localhost:9392"),
	OpenVASUser: getEnv("OPENVAS_USER", "admin"),
	OpenVASPass: getEnv("OPENVAS_PASS", ""),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type Asset struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"type"`
	IP          string            `json:"ip,omitempty"`
	Hostname    string            `json:"hostname,omitempty"`
	OS          string            `json:"os,omitempty"`
	Services    []ServiceInfo     `json:"services,omitempty"`
	Tags        []string          `json:"tags,omitempty"`
	Properties  map[string]string `json:"properties,omitempty"`
	LastScanned *time.Time        `json:"last_scanned,omitempty"`
	RiskScore   float64           `json:"risk_score"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type ServiceInfo struct {
	Port     int    `json:"port"`
	Protocol string `json:"protocol"`
	Service  string `json:"service"`
	Version  string `json:"version,omitempty"`
	State    string `json:"state"`
}

type ScanProfile struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Type        string `json:"type"`
	Intensity   string `json:"intensity"`
	Enabled     bool   `json:"enabled"`
}

type Scan struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ProfileID   string    `json:"profile_id"`
	ProfileName string    `json:"profile_name"`
	Targets     []string  `json:"targets"`
	Status      string    `json:"status"`
	Progress    int       `json:"progress"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	ResultID    string    `json:"result_id,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	CreatedBy   string    `json:"created_by,omitempty"`
}

type Vulnerability struct {
	ID           string    `json:"id"`
	ScanID       string    `json:"scan_id"`
	AssetID      string    `json:"asset_id,omitempty"`
	Host         string    `json:"host"`
	Port         int       `json:"port,omitempty"`
	Protocol     string    `json:"protocol,omitempty"`
	Name         string    `json:"name"`
	Description  string    `json:"description"`
	Solution     string    `json:"solution,omitempty"`
	Severity     string    `json:"severity"`
	CVSS         float64   `json:"cvss"`
	CVSSVector   string    `json:"cvss_vector,omitempty"`
	CVE          []string  `json:"cve,omitempty"`
	References   []string  `json:"references,omitempty"`
	Status       string    `json:"status"`
	FirstFound   time.Time `json:"first_found"`
	LastFound    time.Time `json:"last_found"`
	FixedAt      *time.Time `json:"fixed_at,omitempty"`
}

type ScanResult struct {
	ID              string    `json:"id"`
	ScanID          string    `json:"scan_id"`
	TotalHosts      int       `json:"total_hosts"`
	ScannedHosts    int       `json:"scanned_hosts"`
	TotalVulns      int       `json:"total_vulnerabilities"`
	CriticalCount   int       `json:"critical_count"`
	HighCount       int       `json:"high_count"`
	MediumCount     int       `json:"medium_count"`
	LowCount        int       `json:"low_count"`
	InfoCount       int       `json:"info_count"`
	CompletedAt     time.Time `json:"completed_at"`
}

type Report struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ScanID      string    `json:"scan_id"`
	Format      string    `json:"format"`
	Status      string    `json:"status"`
	DownloadURL string    `json:"download_url,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type Schedule struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	ScanID     string    `json:"scan_id"`
	Frequency  string    `json:"frequency"`
	CronExpr   string    `json:"cron_expression,omitempty"`
	NextRun    time.Time `json:"next_run"`
	LastRun    *time.Time `json:"last_run,omitempty"`
	Enabled    bool      `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
}

// Stores
type AssetStore struct {
	sync.RWMutex
	assets map[string]*Asset
}

type ScanStore struct {
	sync.RWMutex
	scans map[string]*Scan
}

type VulnStore struct {
	sync.RWMutex
	vulns map[string]*Vulnerability
}

type ResultStore struct {
	sync.RWMutex
	results map[string]*ScanResult
}

type ScheduleStore struct {
	sync.RWMutex
	schedules map[string]*Schedule
}

var (
	assetStore    = &AssetStore{assets: make(map[string]*Asset)}
	scanStore     = &ScanStore{scans: make(map[string]*Scan)}
	vulnStore     = &VulnStore{vulns: make(map[string]*Vulnerability)}
	resultStore   = &ResultStore{results: make(map[string]*ScanResult)}
	scheduleStore = &ScheduleStore{schedules: make(map[string]*Schedule)}
)

// Pre-defined scan profiles
var scanProfiles = []ScanProfile{
	{ID: "full-fast", Name: "Full and Fast", Description: "Complete vulnerability scan with optimized speed", Type: "vulnerability", Intensity: "high", Enabled: true},
	{ID: "full-deep", Name: "Full and Deep", Description: "Thorough vulnerability scan with maximum depth", Type: "vulnerability", Intensity: "very_high", Enabled: true},
	{ID: "discovery", Name: "Host Discovery", Description: "Network discovery and host enumeration", Type: "discovery", Intensity: "low", Enabled: true},
	{ID: "web-app", Name: "Web Application", Description: "Web application vulnerability assessment", Type: "webapp", Intensity: "medium", Enabled: true},
	{ID: "compliance", Name: "Compliance Check", Description: "Configuration and compliance verification", Type: "compliance", Intensity: "medium", Enabled: true},
	{ID: "quick", Name: "Quick Scan", Description: "Fast scan for critical vulnerabilities only", Type: "vulnerability", Intensity: "low", Enabled: true},
}

func init() {
	// Initialize mock assets
	assetStore.assets["asset-001"] = &Asset{
		ID:       "asset-001",
		Name:     "cvp-host-01",
		Type:     "server",
		IP:       "192.168.1.100",
		Hostname: "cvp-host-01.local",
		OS:       "CVP Linux 6.6",
		Services: []ServiceInfo{
			{Port: 22, Protocol: "tcp", Service: "ssh", Version: "OpenSSH 9.0", State: "open"},
			{Port: 443, Protocol: "tcp", Service: "https", Version: "nginx 1.25", State: "open"},
			{Port: 8080, Protocol: "tcp", Service: "http", Version: "CVP API", State: "open"},
		},
		Tags:      []string{"hypervisor", "production"},
		RiskScore: 3.5,
		CreatedAt: time.Now().Add(-30 * 24 * time.Hour),
		UpdatedAt: time.Now(),
	}

	assetStore.assets["asset-002"] = &Asset{
		ID:       "asset-002",
		Name:     "cpc-appliance",
		Type:     "appliance",
		IP:       "192.168.1.101",
		Hostname: "cpc-appliance.local",
		OS:       "Alpine Linux 3.19",
		Services: []ServiceInfo{
			{Port: 22, Protocol: "tcp", Service: "ssh", State: "open"},
			{Port: 443, Protocol: "tcp", Service: "https", State: "open"},
			{Port: 6443, Protocol: "tcp", Service: "k8s-api", State: "open"},
		},
		Tags:      []string{"appliance", "k8s"},
		RiskScore: 2.8,
		CreatedAt: time.Now().Add(-15 * 24 * time.Hour),
		UpdatedAt: time.Now(),
	}

	// Initialize some mock vulnerabilities
	generateMockVulnerabilities()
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
			"service":   "vapt",
			"timestamp": time.Now().UTC(),
		})
	})

	// Dashboard
	r.GET("/dashboard", getDashboard)
	r.GET("/dashboard/risk-trend", getRiskTrend)

	// Asset routes
	r.GET("/assets", listAssets)
	r.POST("/assets", createAsset)
	r.GET("/assets/:id", getAsset)
	r.PUT("/assets/:id", updateAsset)
	r.DELETE("/assets/:id", deleteAsset)
	r.POST("/assets/discover", discoverAssets)
	r.GET("/assets/:id/vulnerabilities", getAssetVulnerabilities)

	// Scan profile routes
	r.GET("/profiles", listProfiles)
	r.GET("/profiles/:id", getProfile)

	// Scan routes
	r.GET("/scans", listScans)
	r.POST("/scans", createScan)
	r.GET("/scans/:id", getScan)
	r.POST("/scans/:id/start", startScan)
	r.POST("/scans/:id/stop", stopScan)
	r.DELETE("/scans/:id", deleteScan)
	r.GET("/scans/:id/progress", getScanProgress)

	// Vulnerability routes
	r.GET("/vulnerabilities", listVulnerabilities)
	r.GET("/vulnerabilities/:id", getVulnerability)
	r.PUT("/vulnerabilities/:id", updateVulnerability)
	r.POST("/vulnerabilities/:id/verify", verifyVulnerability)
	r.POST("/vulnerabilities/:id/false-positive", markFalsePositive)
	r.GET("/vulnerabilities/cve/:cve", getVulnerabilitiesByCVE)

	// Result routes
	r.GET("/results", listResults)
	r.GET("/results/:id", getResult)

	// Report routes
	r.GET("/reports", listReports)
	r.POST("/reports", generateReport)
	r.GET("/reports/:id", getReport)
	r.GET("/reports/:id/download", downloadReport)

	// Schedule routes
	r.GET("/schedules", listSchedules)
	r.POST("/schedules", createSchedule)
	r.GET("/schedules/:id", getSchedule)
	r.PUT("/schedules/:id", updateSchedule)
	r.DELETE("/schedules/:id", deleteSchedule)
	r.POST("/schedules/:id/enable", enableSchedule)
	r.POST("/schedules/:id/disable", disableSchedule)

	// CVE database routes
	r.GET("/cve/search", searchCVE)
	r.GET("/cve/:id", getCVEDetails)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("VAPT service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down VAPT service...")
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

// Dashboard handlers
func getDashboard(c *gin.Context) {
	assetStore.RLock()
	totalAssets := len(assetStore.assets)
	assetStore.RUnlock()

	vulnStore.RLock()
	var criticalVulns, highVulns, mediumVulns, lowVulns, openVulns int
	for _, v := range vulnStore.vulns {
		if v.Status == "open" {
			openVulns++
			switch v.Severity {
			case "critical":
				criticalVulns++
			case "high":
				highVulns++
			case "medium":
				mediumVulns++
			case "low":
				lowVulns++
			}
		}
	}
	totalVulns := len(vulnStore.vulns)
	vulnStore.RUnlock()

	scanStore.RLock()
	runningScans := 0
	for _, s := range scanStore.scans {
		if s.Status == "running" {
			runningScans++
		}
	}
	scanStore.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"assets": gin.H{
			"total": totalAssets,
		},
		"vulnerabilities": gin.H{
			"total":    totalVulns,
			"open":     openVulns,
			"critical": criticalVulns,
			"high":     highVulns,
			"medium":   mediumVulns,
			"low":      lowVulns,
		},
		"scans": gin.H{
			"running": runningScans,
		},
		"risk_score":   calculateOverallRisk(),
		"last_updated": time.Now().UTC(),
	})
}

func getRiskTrend(c *gin.Context) {
	// Return mock risk trend data
	trend := make([]gin.H, 0)
	for i := 30; i >= 0; i-- {
		date := time.Now().Add(-time.Duration(i) * 24 * time.Hour)
		trend = append(trend, gin.H{
			"date":  date.Format("2006-01-02"),
			"score": 3.5 + float64(i%10)/10,
		})
	}

	c.JSON(http.StatusOK, gin.H{"items": trend})
}

// Asset handlers
func listAssets(c *gin.Context) {
	assetStore.RLock()
	defer assetStore.RUnlock()

	assetType := c.Query("type")
	assets := make([]*Asset, 0)

	for _, a := range assetStore.assets {
		if assetType != "" && a.Type != assetType {
			continue
		}
		assets = append(assets, a)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": assets,
		"total": len(assets),
	})
}

func createAsset(c *gin.Context) {
	var req struct {
		Name       string            `json:"name" binding:"required"`
		Type       string            `json:"type" binding:"required"`
		IP         string            `json:"ip"`
		Hostname   string            `json:"hostname"`
		Tags       []string          `json:"tags"`
		Properties map[string]string `json:"properties"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	asset := &Asset{
		ID:         uuid.New().String(),
		Name:       req.Name,
		Type:       req.Type,
		IP:         req.IP,
		Hostname:   req.Hostname,
		Tags:       req.Tags,
		Properties: req.Properties,
		RiskScore:  0,
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	assetStore.Lock()
	assetStore.assets[asset.ID] = asset
	assetStore.Unlock()

	c.JSON(http.StatusCreated, asset)
}

func getAsset(c *gin.Context) {
	id := c.Param("id")

	assetStore.RLock()
	asset, exists := assetStore.assets[id]
	assetStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
		return
	}

	c.JSON(http.StatusOK, asset)
}

func updateAsset(c *gin.Context) {
	id := c.Param("id")

	assetStore.Lock()
	defer assetStore.Unlock()

	asset, exists := assetStore.assets[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
		return
	}

	var req struct {
		Name       string            `json:"name"`
		IP         string            `json:"ip"`
		Hostname   string            `json:"hostname"`
		Tags       []string          `json:"tags"`
		Properties map[string]string `json:"properties"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		asset.Name = req.Name
	}
	if req.IP != "" {
		asset.IP = req.IP
	}
	if req.Hostname != "" {
		asset.Hostname = req.Hostname
	}
	if req.Tags != nil {
		asset.Tags = req.Tags
	}
	if req.Properties != nil {
		asset.Properties = req.Properties
	}
	asset.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, asset)
}

func deleteAsset(c *gin.Context) {
	id := c.Param("id")

	assetStore.Lock()
	defer assetStore.Unlock()

	if _, exists := assetStore.assets[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
		return
	}

	delete(assetStore.assets, id)
	c.Status(http.StatusNoContent)
}

func discoverAssets(c *gin.Context) {
	var req struct {
		Network string `json:"network" binding:"required"`
		Type    string `json:"type"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Simulate asset discovery
	c.JSON(http.StatusAccepted, gin.H{
		"message": "Asset discovery initiated",
		"network": req.Network,
		"status":  "running",
	})
}

func getAssetVulnerabilities(c *gin.Context) {
	id := c.Param("id")

	assetStore.RLock()
	_, exists := assetStore.assets[id]
	assetStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Asset not found"})
		return
	}

	vulnStore.RLock()
	defer vulnStore.RUnlock()

	vulns := make([]*Vulnerability, 0)
	for _, v := range vulnStore.vulns {
		if v.AssetID == id {
			vulns = append(vulns, v)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": vulns,
		"total": len(vulns),
	})
}

// Profile handlers
func listProfiles(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": scanProfiles})
}

func getProfile(c *gin.Context) {
	id := c.Param("id")

	for _, p := range scanProfiles {
		if p.ID == id {
			c.JSON(http.StatusOK, p)
			return
		}
	}

	c.JSON(http.StatusNotFound, gin.H{"error": "Profile not found"})
}

// Scan handlers
func listScans(c *gin.Context) {
	scanStore.RLock()
	defer scanStore.RUnlock()

	status := c.Query("status")
	scans := make([]*Scan, 0)

	for _, s := range scanStore.scans {
		if status != "" && s.Status != status {
			continue
		}
		scans = append(scans, s)
	}

	// Sort by creation time descending
	sort.Slice(scans, func(i, j int) bool {
		return scans[i].CreatedAt.After(scans[j].CreatedAt)
	})

	c.JSON(http.StatusOK, gin.H{
		"items": scans,
		"total": len(scans),
	})
}

func createScan(c *gin.Context) {
	var req struct {
		Name      string   `json:"name" binding:"required"`
		ProfileID string   `json:"profile_id" binding:"required"`
		Targets   []string `json:"targets" binding:"required,min=1"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Find profile
	var profileName string
	for _, p := range scanProfiles {
		if p.ID == req.ProfileID {
			profileName = p.Name
			break
		}
	}

	if profileName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid profile ID"})
		return
	}

	scan := &Scan{
		ID:          uuid.New().String(),
		Name:        req.Name,
		ProfileID:   req.ProfileID,
		ProfileName: profileName,
		Targets:     req.Targets,
		Status:      "created",
		Progress:    0,
		CreatedAt:   time.Now(),
	}

	scanStore.Lock()
	scanStore.scans[scan.ID] = scan
	scanStore.Unlock()

	c.JSON(http.StatusCreated, scan)
}

func getScan(c *gin.Context) {
	id := c.Param("id")

	scanStore.RLock()
	scan, exists := scanStore.scans[id]
	scanStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Scan not found"})
		return
	}

	c.JSON(http.StatusOK, scan)
}

func startScan(c *gin.Context) {
	id := c.Param("id")

	scanStore.Lock()
	scan, exists := scanStore.scans[id]
	if !exists {
		scanStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Scan not found"})
		return
	}

	if scan.Status == "running" {
		scanStore.Unlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "Scan is already running"})
		return
	}

	now := time.Now()
	scan.Status = "running"
	scan.StartedAt = &now
	scan.Progress = 0
	scanStore.Unlock()

	// Run scan in background
	go executeScan(scan)

	c.JSON(http.StatusOK, gin.H{
		"message": "Scan started",
		"scan_id": id,
	})
}

func stopScan(c *gin.Context) {
	id := c.Param("id")

	scanStore.Lock()
	defer scanStore.Unlock()

	scan, exists := scanStore.scans[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Scan not found"})
		return
	}

	if scan.Status != "running" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Scan is not running"})
		return
	}

	scan.Status = "stopped"

	c.JSON(http.StatusOK, gin.H{
		"message": "Scan stopped",
		"scan_id": id,
	})
}

func deleteScan(c *gin.Context) {
	id := c.Param("id")

	scanStore.Lock()
	defer scanStore.Unlock()

	scan, exists := scanStore.scans[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Scan not found"})
		return
	}

	if scan.Status == "running" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot delete running scan"})
		return
	}

	delete(scanStore.scans, id)
	c.Status(http.StatusNoContent)
}

func getScanProgress(c *gin.Context) {
	id := c.Param("id")

	scanStore.RLock()
	scan, exists := scanStore.scans[id]
	scanStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Scan not found"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"scan_id":  id,
		"status":   scan.Status,
		"progress": scan.Progress,
	})
}

// Vulnerability handlers
func listVulnerabilities(c *gin.Context) {
	vulnStore.RLock()
	defer vulnStore.RUnlock()

	severity := c.Query("severity")
	status := c.Query("status")
	vulns := make([]*Vulnerability, 0)

	for _, v := range vulnStore.vulns {
		if severity != "" && v.Severity != severity {
			continue
		}
		if status != "" && v.Status != status {
			continue
		}
		vulns = append(vulns, v)
	}

	// Sort by CVSS descending
	sort.Slice(vulns, func(i, j int) bool {
		return vulns[i].CVSS > vulns[j].CVSS
	})

	c.JSON(http.StatusOK, gin.H{
		"items": vulns,
		"total": len(vulns),
	})
}

func getVulnerability(c *gin.Context) {
	id := c.Param("id")

	vulnStore.RLock()
	vuln, exists := vulnStore.vulns[id]
	vulnStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Vulnerability not found"})
		return
	}

	c.JSON(http.StatusOK, vuln)
}

func updateVulnerability(c *gin.Context) {
	id := c.Param("id")

	vulnStore.Lock()
	defer vulnStore.Unlock()

	vuln, exists := vulnStore.vulns[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Vulnerability not found"})
		return
	}

	var req struct {
		Status string `json:"status"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Status != "" {
		vuln.Status = req.Status
		if req.Status == "fixed" {
			now := time.Now()
			vuln.FixedAt = &now
		}
	}

	c.JSON(http.StatusOK, vuln)
}

func verifyVulnerability(c *gin.Context) {
	id := c.Param("id")

	vulnStore.RLock()
	vuln, exists := vulnStore.vulns[id]
	vulnStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Vulnerability not found"})
		return
	}

	// Simulate verification
	c.JSON(http.StatusOK, gin.H{
		"vulnerability_id": id,
		"verified":         true,
		"message":          "Vulnerability confirmed",
		"tested_at":        time.Now(),
		"current_status":   vuln.Status,
	})
}

func markFalsePositive(c *gin.Context) {
	id := c.Param("id")

	vulnStore.Lock()
	defer vulnStore.Unlock()

	vuln, exists := vulnStore.vulns[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Vulnerability not found"})
		return
	}

	vuln.Status = "false_positive"

	c.JSON(http.StatusOK, vuln)
}

func getVulnerabilitiesByCVE(c *gin.Context) {
	cve := c.Param("cve")

	vulnStore.RLock()
	defer vulnStore.RUnlock()

	vulns := make([]*Vulnerability, 0)
	for _, v := range vulnStore.vulns {
		for _, c := range v.CVE {
			if c == cve {
				vulns = append(vulns, v)
				break
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"cve":   cve,
		"items": vulns,
		"total": len(vulns),
	})
}

// Result handlers
func listResults(c *gin.Context) {
	resultStore.RLock()
	defer resultStore.RUnlock()

	results := make([]*ScanResult, 0)
	for _, r := range resultStore.results {
		results = append(results, r)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": results,
		"total": len(results),
	})
}

func getResult(c *gin.Context) {
	id := c.Param("id")

	resultStore.RLock()
	result, exists := resultStore.results[id]
	resultStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Result not found"})
		return
	}

	c.JSON(http.StatusOK, result)
}

// Report handlers
func listReports(c *gin.Context) {
	reports := []Report{
		{ID: "rpt-001", Name: "Weekly Scan Report", ScanID: "scan-001", Format: "pdf", Status: "completed", DownloadURL: "/reports/rpt-001/download", CreatedAt: time.Now().Add(-24 * time.Hour)},
		{ID: "rpt-002", Name: "Compliance Report", ScanID: "scan-002", Format: "html", Status: "completed", DownloadURL: "/reports/rpt-002/download", CreatedAt: time.Now().Add(-48 * time.Hour)},
	}

	c.JSON(http.StatusOK, gin.H{"items": reports})
}

func generateReport(c *gin.Context) {
	var req struct {
		Name   string `json:"name" binding:"required"`
		ScanID string `json:"scan_id" binding:"required"`
		Format string `json:"format" binding:"required,oneof=pdf html csv xml"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	report := Report{
		ID:        uuid.New().String(),
		Name:      req.Name,
		ScanID:    req.ScanID,
		Format:    req.Format,
		Status:    "generating",
		CreatedAt: time.Now(),
	}

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Report generation started",
		"report":  report,
	})
}

func getReport(c *gin.Context) {
	id := c.Param("id")

	report := Report{
		ID:          id,
		Name:        "Scan Report",
		ScanID:      "scan-001",
		Format:      "pdf",
		Status:      "completed",
		DownloadURL: "/reports/" + id + "/download",
		CreatedAt:   time.Now(),
	}

	c.JSON(http.StatusOK, report)
}

func downloadReport(c *gin.Context) {
	id := c.Param("id")

	c.JSON(http.StatusOK, gin.H{
		"message":  "Report download",
		"id":       id,
		"filename": "scan-report-" + id + ".pdf",
	})
}

// Schedule handlers
func listSchedules(c *gin.Context) {
	scheduleStore.RLock()
	defer scheduleStore.RUnlock()

	schedules := make([]*Schedule, 0)
	for _, s := range scheduleStore.schedules {
		schedules = append(schedules, s)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": schedules,
		"total": len(schedules),
	})
}

func createSchedule(c *gin.Context) {
	var req struct {
		Name      string `json:"name" binding:"required"`
		ScanID    string `json:"scan_id" binding:"required"`
		Frequency string `json:"frequency" binding:"required,oneof=daily weekly monthly"`
		CronExpr  string `json:"cron_expression"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schedule := &Schedule{
		ID:        uuid.New().String(),
		Name:      req.Name,
		ScanID:    req.ScanID,
		Frequency: req.Frequency,
		CronExpr:  req.CronExpr,
		NextRun:   calculateNextRun(req.Frequency),
		Enabled:   true,
		CreatedAt: time.Now(),
	}

	scheduleStore.Lock()
	scheduleStore.schedules[schedule.ID] = schedule
	scheduleStore.Unlock()

	c.JSON(http.StatusCreated, schedule)
}

func getSchedule(c *gin.Context) {
	id := c.Param("id")

	scheduleStore.RLock()
	schedule, exists := scheduleStore.schedules[id]
	scheduleStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Schedule not found"})
		return
	}

	c.JSON(http.StatusOK, schedule)
}

func updateSchedule(c *gin.Context) {
	id := c.Param("id")

	scheduleStore.Lock()
	defer scheduleStore.Unlock()

	schedule, exists := scheduleStore.schedules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Schedule not found"})
		return
	}

	var req struct {
		Name      string `json:"name"`
		Frequency string `json:"frequency"`
		CronExpr  string `json:"cron_expression"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		schedule.Name = req.Name
	}
	if req.Frequency != "" {
		schedule.Frequency = req.Frequency
		schedule.NextRun = calculateNextRun(req.Frequency)
	}
	if req.CronExpr != "" {
		schedule.CronExpr = req.CronExpr
	}

	c.JSON(http.StatusOK, schedule)
}

func deleteSchedule(c *gin.Context) {
	id := c.Param("id")

	scheduleStore.Lock()
	defer scheduleStore.Unlock()

	if _, exists := scheduleStore.schedules[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Schedule not found"})
		return
	}

	delete(scheduleStore.schedules, id)
	c.Status(http.StatusNoContent)
}

func enableSchedule(c *gin.Context) {
	id := c.Param("id")

	scheduleStore.Lock()
	defer scheduleStore.Unlock()

	schedule, exists := scheduleStore.schedules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Schedule not found"})
		return
	}

	schedule.Enabled = true
	schedule.NextRun = calculateNextRun(schedule.Frequency)

	c.JSON(http.StatusOK, schedule)
}

func disableSchedule(c *gin.Context) {
	id := c.Param("id")

	scheduleStore.Lock()
	defer scheduleStore.Unlock()

	schedule, exists := scheduleStore.schedules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Schedule not found"})
		return
	}

	schedule.Enabled = false

	c.JSON(http.StatusOK, schedule)
}

// CVE handlers
func searchCVE(c *gin.Context) {
	query := c.Query("q")

	// Return mock CVE search results
	results := []gin.H{
		{"cve_id": "CVE-2024-0001", "description": "Remote code execution in Example Software", "cvss": 9.8, "severity": "critical", "published": "2024-01-15"},
		{"cve_id": "CVE-2024-0002", "description": "SQL injection in Example Web App", "cvss": 8.5, "severity": "high", "published": "2024-01-10"},
		{"cve_id": "CVE-2024-0003", "description": "Cross-site scripting in Example CMS", "cvss": 6.1, "severity": "medium", "published": "2024-01-05"},
	}

	c.JSON(http.StatusOK, gin.H{
		"query":   query,
		"items":   results,
		"total":   len(results),
	})
}

func getCVEDetails(c *gin.Context) {
	cveID := c.Param("id")

	cve := gin.H{
		"cve_id":      cveID,
		"description": "Sample vulnerability description",
		"cvss":        7.5,
		"cvss_vector": "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:H",
		"severity":    "high",
		"published":   "2024-01-01",
		"references": []string{
			"https://nvd.nist.gov/vuln/detail/" + cveID,
			"https://cve.mitre.org/cgi-bin/cvename.cgi?name=" + cveID,
		},
		"affected_products": []gin.H{
			{"vendor": "Example Vendor", "product": "Example Product", "versions": []string{"1.0", "1.1", "1.2"}},
		},
	}

	c.JSON(http.StatusOK, cve)
}

// Helper functions
func executeScan(scan *Scan) {
	log.Printf("Starting scan %s", scan.ID)

	// Simulate scan progress
	for i := 0; i <= 100; i += 5 {
		time.Sleep(500 * time.Millisecond)

		scanStore.Lock()
		if scan.Status != "running" {
			scanStore.Unlock()
			return
		}
		scan.Progress = i
		scanStore.Unlock()
	}

	// Complete scan
	scanStore.Lock()
	now := time.Now()
	scan.Status = "completed"
	scan.CompletedAt = &now
	scan.Progress = 100
	scanStore.Unlock()

	// Generate mock results
	result := &ScanResult{
		ID:            uuid.New().String(),
		ScanID:        scan.ID,
		TotalHosts:    len(scan.Targets),
		ScannedHosts:  len(scan.Targets),
		TotalVulns:    15,
		CriticalCount: 1,
		HighCount:     3,
		MediumCount:   6,
		LowCount:      5,
		CompletedAt:   now,
	}

	resultStore.Lock()
	resultStore.results[result.ID] = result
	scanStore.Lock()
	scan.ResultID = result.ID
	scanStore.Unlock()
	resultStore.Unlock()

	log.Printf("Scan %s completed", scan.ID)
}

func generateMockVulnerabilities() {
	vulns := []struct {
		name     string
		severity string
		cvss     float64
		cve      []string
	}{
		{"OpenSSH Authentication Bypass", "critical", 9.8, []string{"CVE-2024-0001"}},
		{"SSL/TLS Weak Cipher Suites", "high", 7.5, []string{"CVE-2024-0002"}},
		{"HTTP Server Information Disclosure", "medium", 5.3, []string{}},
		{"DNS Zone Transfer", "medium", 5.0, []string{}},
		{"SSH Weak Key Exchange", "low", 3.7, []string{}},
	}

	for i, v := range vulns {
		vuln := &Vulnerability{
			ID:          uuid.New().String(),
			ScanID:      "initial-scan",
			AssetID:     "asset-001",
			Host:        "192.168.1.100",
			Port:        22 + i*100,
			Protocol:    "tcp",
			Name:        v.name,
			Description: "Description for " + v.name,
			Severity:    v.severity,
			CVSS:        v.cvss,
			CVE:         v.cve,
			Status:      "open",
			FirstFound:  time.Now().Add(-7 * 24 * time.Hour),
			LastFound:   time.Now(),
		}

		vulnStore.vulns[vuln.ID] = vuln
	}
}

func calculateOverallRisk() float64 {
	vulnStore.RLock()
	defer vulnStore.RUnlock()

	if len(vulnStore.vulns) == 0 {
		return 0
	}

	var totalScore float64
	var count int
	for _, v := range vulnStore.vulns {
		if v.Status == "open" {
			totalScore += v.CVSS
			count++
		}
	}

	if count == 0 {
		return 0
	}

	return totalScore / float64(count)
}

func calculateNextRun(frequency string) time.Time {
	now := time.Now()
	switch frequency {
	case "daily":
		return now.Add(24 * time.Hour)
	case "weekly":
		return now.Add(7 * 24 * time.Hour)
	case "monthly":
		return now.AddDate(0, 1, 0)
	default:
		return now.Add(24 * time.Hour)
	}
}

// JSON helper
func toJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
