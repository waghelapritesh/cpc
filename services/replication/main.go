// CPC Replication Service
// Provides data protection, backup, and disaster recovery
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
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
	Port      string
	CVPAPIUrl string
}

var config = &Config{
	Port:      getEnv("CPC_REPLICATION_PORT", "8083"),
	CVPAPIUrl: getEnv("CVP_API_URL", "http://cvp-api:8080"),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type ReplicationPolicy struct {
	ID               string    `json:"id"`
	Name             string    `json:"name"`
	Description      string    `json:"description,omitempty"`
	SourceVMID       string    `json:"source_vm_id"`
	SourceVMName     string    `json:"source_vm_name,omitempty"`
	TargetSiteID     string    `json:"target_site_id"`
	TargetSiteName   string    `json:"target_site_name,omitempty"`
	RPOMinutes       int       `json:"rpo_minutes"`
	RTOMinutes       int       `json:"rto_minutes"`
	RetentionDays    int       `json:"retention_days"`
	CompressionLevel string    `json:"compression_level"`
	EncryptionEnabled bool     `json:"encryption_enabled"`
	Status           string    `json:"status"`
	LastSyncTime     *time.Time `json:"last_sync_time,omitempty"`
	NextSyncTime     *time.Time `json:"next_sync_time,omitempty"`
	BytesReplicated  int64     `json:"bytes_replicated"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type ReplicationSite struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	Endpoint    string    `json:"endpoint"`
	Status      string    `json:"status"`
	Capacity    int64     `json:"capacity_bytes"`
	Used        int64     `json:"used_bytes"`
	Policies    int       `json:"policies_count"`
	LastContact *time.Time `json:"last_contact,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type ReplicationJob struct {
	ID          string     `json:"id"`
	PolicyID    string     `json:"policy_id"`
	Type        string     `json:"type"`
	Status      string     `json:"status"`
	Progress    int        `json:"progress"`
	BytesSent   int64      `json:"bytes_sent"`
	BytesTotal  int64      `json:"bytes_total"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	ErrorMsg    string     `json:"error_message,omitempty"`
}

type RecoveryPoint struct {
	ID            string    `json:"id"`
	PolicyID      string    `json:"policy_id"`
	VMName        string    `json:"vm_name"`
	SizeBytes     int64     `json:"size_bytes"`
	Type          string    `json:"type"`
	Consistent    bool      `json:"consistent"`
	CreatedAt     time.Time `json:"created_at"`
	ExpiresAt     time.Time `json:"expires_at"`
}

type FailoverPlan struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	Description    string    `json:"description,omitempty"`
	SourceSiteID   string    `json:"source_site_id"`
	TargetSiteID   string    `json:"target_site_id"`
	PolicyIDs      []string  `json:"policy_ids"`
	PowerOnOrder   []string  `json:"power_on_order"`
	NetworkMapping map[string]string `json:"network_mapping"`
	TestMode       bool      `json:"test_mode"`
	Status         string    `json:"status"`
	LastTestDate   *time.Time `json:"last_test_date,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
}

// Stores
type PolicyStore struct {
	sync.RWMutex
	policies map[string]*ReplicationPolicy
}

type SiteStore struct {
	sync.RWMutex
	sites map[string]*ReplicationSite
}

type JobStore struct {
	sync.RWMutex
	jobs map[string]*ReplicationJob
}

type RecoveryPointStore struct {
	sync.RWMutex
	points map[string]*RecoveryPoint
}

type FailoverPlanStore struct {
	sync.RWMutex
	plans map[string]*FailoverPlan
}

var (
	policyStore   = &PolicyStore{policies: make(map[string]*ReplicationPolicy)}
	siteStore     = &SiteStore{sites: make(map[string]*ReplicationSite)}
	jobStore      = &JobStore{jobs: make(map[string]*ReplicationJob)}
	rpStore       = &RecoveryPointStore{points: make(map[string]*RecoveryPoint)}
	failoverStore = &FailoverPlanStore{plans: make(map[string]*FailoverPlan)}
)

func init() {
	// Initialize default replication site (local)
	siteStore.sites["local"] = &ReplicationSite{
		ID:        "local",
		Name:      "Local Site",
		Type:      "primary",
		Endpoint:  "localhost",
		Status:    "online",
		Capacity:  1000 * 1024 * 1024 * 1024, // 1TB
		Used:      100 * 1024 * 1024 * 1024,  // 100GB
		CreatedAt: time.Now(),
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
			"service":   "replication",
			"timestamp": time.Now().UTC(),
		})
	})

	// Policy routes
	r.GET("/policies", listPolicies)
	r.POST("/policies", createPolicy)
	r.GET("/policies/:id", getPolicy)
	r.PUT("/policies/:id", updatePolicy)
	r.DELETE("/policies/:id", deletePolicy)
	r.POST("/policies/:id/enable", enablePolicy)
	r.POST("/policies/:id/disable", disablePolicy)
	r.POST("/policies/:id/sync-now", syncNow)

	// Site routes
	r.GET("/sites", listSites)
	r.POST("/sites", createSite)
	r.GET("/sites/:id", getSite)
	r.PUT("/sites/:id", updateSite)
	r.DELETE("/sites/:id", deleteSite)
	r.POST("/sites/:id/test", testSite)

	// Job routes
	r.GET("/jobs", listJobs)
	r.GET("/jobs/:id", getJob)
	r.POST("/jobs/:id/cancel", cancelJob)

	// Recovery point routes
	r.GET("/recovery-points", listRecoveryPoints)
	r.GET("/recovery-points/:id", getRecoveryPoint)
	r.DELETE("/recovery-points/:id", deleteRecoveryPoint)
	r.POST("/recovery-points/:id/restore", restoreFromPoint)

	// Failover routes
	r.GET("/failover-plans", listFailoverPlans)
	r.POST("/failover-plans", createFailoverPlan)
	r.GET("/failover-plans/:id", getFailoverPlan)
	r.PUT("/failover-plans/:id", updateFailoverPlan)
	r.DELETE("/failover-plans/:id", deleteFailoverPlan)
	r.POST("/failover-plans/:id/test", testFailover)
	r.POST("/failover-plans/:id/execute", executeFailover)
	r.POST("/failover-plans/:id/failback", executeFailback)

	// Dashboard
	r.GET("/dashboard", getDashboard)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// Start background sync scheduler
	go runSyncScheduler()

	go func() {
		log.Printf("Replication service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Replication service...")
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

// Policy handlers
func listPolicies(c *gin.Context) {
	policyStore.RLock()
	defer policyStore.RUnlock()

	status := c.Query("status")
	policies := make([]*ReplicationPolicy, 0)

	for _, p := range policyStore.policies {
		if status != "" && p.Status != status {
			continue
		}
		policies = append(policies, p)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": policies,
		"total": len(policies),
	})
}

func createPolicy(c *gin.Context) {
	var req struct {
		Name              string `json:"name" binding:"required"`
		Description       string `json:"description"`
		SourceVMID        string `json:"source_vm_id" binding:"required"`
		TargetSiteID      string `json:"target_site_id" binding:"required"`
		RPOMinutes        int    `json:"rpo_minutes" binding:"required,min=5,max=1440"`
		RTOMinutes        int    `json:"rto_minutes" binding:"required,min=1,max=480"`
		RetentionDays     int    `json:"retention_days" binding:"required,min=1,max=365"`
		CompressionLevel  string `json:"compression_level"`
		EncryptionEnabled bool   `json:"encryption_enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify target site exists
	siteStore.RLock()
	_, exists := siteStore.sites[req.TargetSiteID]
	siteStore.RUnlock()

	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Target site not found"})
		return
	}

	nextSync := time.Now().Add(time.Duration(req.RPOMinutes) * time.Minute)
	compressionLevel := req.CompressionLevel
	if compressionLevel == "" {
		compressionLevel = "medium"
	}

	policy := &ReplicationPolicy{
		ID:                uuid.New().String(),
		Name:              req.Name,
		Description:       req.Description,
		SourceVMID:        req.SourceVMID,
		TargetSiteID:      req.TargetSiteID,
		RPOMinutes:        req.RPOMinutes,
		RTOMinutes:        req.RTOMinutes,
		RetentionDays:     req.RetentionDays,
		CompressionLevel:  compressionLevel,
		EncryptionEnabled: req.EncryptionEnabled,
		Status:            "active",
		NextSyncTime:      &nextSync,
		CreatedAt:         time.Now(),
		UpdatedAt:         time.Now(),
	}

	policyStore.Lock()
	policyStore.policies[policy.ID] = policy
	policyStore.Unlock()

	// Update site policy count
	siteStore.Lock()
	if site, ok := siteStore.sites[req.TargetSiteID]; ok {
		site.Policies++
	}
	siteStore.Unlock()

	c.JSON(http.StatusCreated, policy)
}

func getPolicy(c *gin.Context) {
	id := c.Param("id")

	policyStore.RLock()
	policy, exists := policyStore.policies[id]
	policyStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Policy not found"})
		return
	}

	c.JSON(http.StatusOK, policy)
}

func updatePolicy(c *gin.Context) {
	id := c.Param("id")

	policyStore.Lock()
	defer policyStore.Unlock()

	policy, exists := policyStore.policies[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Policy not found"})
		return
	}

	var req struct {
		Name              string `json:"name"`
		Description       string `json:"description"`
		RPOMinutes        int    `json:"rpo_minutes"`
		RTOMinutes        int    `json:"rto_minutes"`
		RetentionDays     int    `json:"retention_days"`
		CompressionLevel  string `json:"compression_level"`
		EncryptionEnabled *bool  `json:"encryption_enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		policy.Name = req.Name
	}
	if req.Description != "" {
		policy.Description = req.Description
	}
	if req.RPOMinutes > 0 {
		policy.RPOMinutes = req.RPOMinutes
	}
	if req.RTOMinutes > 0 {
		policy.RTOMinutes = req.RTOMinutes
	}
	if req.RetentionDays > 0 {
		policy.RetentionDays = req.RetentionDays
	}
	if req.CompressionLevel != "" {
		policy.CompressionLevel = req.CompressionLevel
	}
	if req.EncryptionEnabled != nil {
		policy.EncryptionEnabled = *req.EncryptionEnabled
	}
	policy.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, policy)
}

func deletePolicy(c *gin.Context) {
	id := c.Param("id")

	policyStore.Lock()
	policy, exists := policyStore.policies[id]
	if !exists {
		policyStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Policy not found"})
		return
	}

	targetSiteID := policy.TargetSiteID
	delete(policyStore.policies, id)
	policyStore.Unlock()

	// Update site policy count
	siteStore.Lock()
	if site, ok := siteStore.sites[targetSiteID]; ok && site.Policies > 0 {
		site.Policies--
	}
	siteStore.Unlock()

	c.Status(http.StatusNoContent)
}

func enablePolicy(c *gin.Context) {
	id := c.Param("id")

	policyStore.Lock()
	defer policyStore.Unlock()

	policy, exists := policyStore.policies[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Policy not found"})
		return
	}

	policy.Status = "active"
	nextSync := time.Now().Add(time.Duration(policy.RPOMinutes) * time.Minute)
	policy.NextSyncTime = &nextSync
	policy.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, policy)
}

func disablePolicy(c *gin.Context) {
	id := c.Param("id")

	policyStore.Lock()
	defer policyStore.Unlock()

	policy, exists := policyStore.policies[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Policy not found"})
		return
	}

	policy.Status = "disabled"
	policy.NextSyncTime = nil
	policy.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, policy)
}

func syncNow(c *gin.Context) {
	id := c.Param("id")

	policyStore.RLock()
	policy, exists := policyStore.policies[id]
	policyStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Policy not found"})
		return
	}

	// Create and execute sync job
	job := createSyncJob(policy)
	go executeSyncJob(job, policy)

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Sync initiated",
		"job_id":  job.ID,
	})
}

// Site handlers
func listSites(c *gin.Context) {
	siteStore.RLock()
	defer siteStore.RUnlock()

	sites := make([]*ReplicationSite, 0)
	for _, s := range siteStore.sites {
		sites = append(sites, s)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": sites,
		"total": len(sites),
	})
}

func createSite(c *gin.Context) {
	var req struct {
		Name     string `json:"name" binding:"required"`
		Type     string `json:"type" binding:"required,oneof=primary secondary dr"`
		Endpoint string `json:"endpoint" binding:"required"`
		Capacity int64  `json:"capacity_bytes"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	site := &ReplicationSite{
		ID:        uuid.New().String(),
		Name:      req.Name,
		Type:      req.Type,
		Endpoint:  req.Endpoint,
		Status:    "pending",
		Capacity:  req.Capacity,
		CreatedAt: time.Now(),
	}

	siteStore.Lock()
	siteStore.sites[site.ID] = site
	siteStore.Unlock()

	// Test connectivity in background
	go func() {
		if testSiteConnectivity(site) {
			siteStore.Lock()
			site.Status = "online"
			now := time.Now()
			site.LastContact = &now
			siteStore.Unlock()
		} else {
			siteStore.Lock()
			site.Status = "offline"
			siteStore.Unlock()
		}
	}()

	c.JSON(http.StatusCreated, site)
}

func getSite(c *gin.Context) {
	id := c.Param("id")

	siteStore.RLock()
	site, exists := siteStore.sites[id]
	siteStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Site not found"})
		return
	}

	c.JSON(http.StatusOK, site)
}

func updateSite(c *gin.Context) {
	id := c.Param("id")

	siteStore.Lock()
	defer siteStore.Unlock()

	site, exists := siteStore.sites[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Site not found"})
		return
	}

	var req struct {
		Name     string `json:"name"`
		Endpoint string `json:"endpoint"`
		Capacity int64  `json:"capacity_bytes"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		site.Name = req.Name
	}
	if req.Endpoint != "" {
		site.Endpoint = req.Endpoint
		site.Status = "pending"
	}
	if req.Capacity > 0 {
		site.Capacity = req.Capacity
	}

	c.JSON(http.StatusOK, site)
}

func deleteSite(c *gin.Context) {
	id := c.Param("id")

	siteStore.Lock()
	defer siteStore.Unlock()

	site, exists := siteStore.sites[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Site not found"})
		return
	}

	if site.Policies > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot delete site with active policies"})
		return
	}

	if site.Type == "primary" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot delete primary site"})
		return
	}

	delete(siteStore.sites, id)
	c.Status(http.StatusNoContent)
}

func testSite(c *gin.Context) {
	id := c.Param("id")

	siteStore.RLock()
	site, exists := siteStore.sites[id]
	siteStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Site not found"})
		return
	}

	success := testSiteConnectivity(site)

	siteStore.Lock()
	if success {
		site.Status = "online"
		now := time.Now()
		site.LastContact = &now
	} else {
		site.Status = "offline"
	}
	siteStore.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"success": success,
		"status":  site.Status,
	})
}

// Job handlers
func listJobs(c *gin.Context) {
	jobStore.RLock()
	defer jobStore.RUnlock()

	status := c.Query("status")
	policyID := c.Query("policy_id")
	jobs := make([]*ReplicationJob, 0)

	for _, j := range jobStore.jobs {
		if status != "" && j.Status != status {
			continue
		}
		if policyID != "" && j.PolicyID != policyID {
			continue
		}
		jobs = append(jobs, j)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": jobs,
		"total": len(jobs),
	})
}

func getJob(c *gin.Context) {
	id := c.Param("id")

	jobStore.RLock()
	job, exists := jobStore.jobs[id]
	jobStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}

	c.JSON(http.StatusOK, job)
}

func cancelJob(c *gin.Context) {
	id := c.Param("id")

	jobStore.Lock()
	defer jobStore.Unlock()

	job, exists := jobStore.jobs[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}

	if job.Status != "running" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Can only cancel running jobs"})
		return
	}

	job.Status = "cancelled"

	c.JSON(http.StatusOK, job)
}

// Recovery point handlers
func listRecoveryPoints(c *gin.Context) {
	rpStore.RLock()
	defer rpStore.RUnlock()

	policyID := c.Query("policy_id")
	points := make([]*RecoveryPoint, 0)

	for _, rp := range rpStore.points {
		if policyID != "" && rp.PolicyID != policyID {
			continue
		}
		points = append(points, rp)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": points,
		"total": len(points),
	})
}

func getRecoveryPoint(c *gin.Context) {
	id := c.Param("id")

	rpStore.RLock()
	point, exists := rpStore.points[id]
	rpStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recovery point not found"})
		return
	}

	c.JSON(http.StatusOK, point)
}

func deleteRecoveryPoint(c *gin.Context) {
	id := c.Param("id")

	rpStore.Lock()
	defer rpStore.Unlock()

	if _, exists := rpStore.points[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recovery point not found"})
		return
	}

	delete(rpStore.points, id)
	c.Status(http.StatusNoContent)
}

func restoreFromPoint(c *gin.Context) {
	id := c.Param("id")

	rpStore.RLock()
	point, exists := rpStore.points[id]
	rpStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Recovery point not found"})
		return
	}

	var req struct {
		TargetVMName string `json:"target_vm_name"`
		PowerOn      bool   `json:"power_on"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		req.PowerOn = false
	}

	// Create restore job
	job := &ReplicationJob{
		ID:       uuid.New().String(),
		PolicyID: point.PolicyID,
		Type:     "restore",
		Status:   "running",
	}

	jobStore.Lock()
	jobStore.jobs[job.ID] = job
	jobStore.Unlock()

	// Execute restore in background
	go func() {
		time.Sleep(5 * time.Second) // Simulate restore
		jobStore.Lock()
		job.Status = "completed"
		now := time.Now()
		job.CompletedAt = &now
		job.Progress = 100
		jobStore.Unlock()
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Restore initiated",
		"job_id":  job.ID,
	})
}

// Failover handlers
func listFailoverPlans(c *gin.Context) {
	failoverStore.RLock()
	defer failoverStore.RUnlock()

	plans := make([]*FailoverPlan, 0)
	for _, p := range failoverStore.plans {
		plans = append(plans, p)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": plans,
		"total": len(plans),
	})
}

func createFailoverPlan(c *gin.Context) {
	var req struct {
		Name           string            `json:"name" binding:"required"`
		Description    string            `json:"description"`
		SourceSiteID   string            `json:"source_site_id" binding:"required"`
		TargetSiteID   string            `json:"target_site_id" binding:"required"`
		PolicyIDs      []string          `json:"policy_ids" binding:"required,min=1"`
		PowerOnOrder   []string          `json:"power_on_order"`
		NetworkMapping map[string]string `json:"network_mapping"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	plan := &FailoverPlan{
		ID:             uuid.New().String(),
		Name:           req.Name,
		Description:    req.Description,
		SourceSiteID:   req.SourceSiteID,
		TargetSiteID:   req.TargetSiteID,
		PolicyIDs:      req.PolicyIDs,
		PowerOnOrder:   req.PowerOnOrder,
		NetworkMapping: req.NetworkMapping,
		Status:         "ready",
		CreatedAt:      time.Now(),
	}

	failoverStore.Lock()
	failoverStore.plans[plan.ID] = plan
	failoverStore.Unlock()

	c.JSON(http.StatusCreated, plan)
}

func getFailoverPlan(c *gin.Context) {
	id := c.Param("id")

	failoverStore.RLock()
	plan, exists := failoverStore.plans[id]
	failoverStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Failover plan not found"})
		return
	}

	c.JSON(http.StatusOK, plan)
}

func updateFailoverPlan(c *gin.Context) {
	id := c.Param("id")

	failoverStore.Lock()
	defer failoverStore.Unlock()

	plan, exists := failoverStore.plans[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Failover plan not found"})
		return
	}

	var req struct {
		Name           string            `json:"name"`
		Description    string            `json:"description"`
		PolicyIDs      []string          `json:"policy_ids"`
		PowerOnOrder   []string          `json:"power_on_order"`
		NetworkMapping map[string]string `json:"network_mapping"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		plan.Name = req.Name
	}
	if req.Description != "" {
		plan.Description = req.Description
	}
	if len(req.PolicyIDs) > 0 {
		plan.PolicyIDs = req.PolicyIDs
	}
	if len(req.PowerOnOrder) > 0 {
		plan.PowerOnOrder = req.PowerOnOrder
	}
	if req.NetworkMapping != nil {
		plan.NetworkMapping = req.NetworkMapping
	}

	c.JSON(http.StatusOK, plan)
}

func deleteFailoverPlan(c *gin.Context) {
	id := c.Param("id")

	failoverStore.Lock()
	defer failoverStore.Unlock()

	if _, exists := failoverStore.plans[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Failover plan not found"})
		return
	}

	delete(failoverStore.plans, id)
	c.Status(http.StatusNoContent)
}

func testFailover(c *gin.Context) {
	id := c.Param("id")

	failoverStore.Lock()
	plan, exists := failoverStore.plans[id]
	if !exists {
		failoverStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Failover plan not found"})
		return
	}

	plan.TestMode = true
	plan.Status = "testing"
	failoverStore.Unlock()

	// Execute test failover in background
	go func() {
		time.Sleep(10 * time.Second) // Simulate test

		failoverStore.Lock()
		plan.Status = "ready"
		plan.TestMode = false
		now := time.Now()
		plan.LastTestDate = &now
		failoverStore.Unlock()
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Failover test initiated",
		"plan_id": id,
	})
}

func executeFailover(c *gin.Context) {
	id := c.Param("id")

	failoverStore.Lock()
	plan, exists := failoverStore.plans[id]
	if !exists {
		failoverStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Failover plan not found"})
		return
	}

	if plan.Status == "executing" {
		failoverStore.Unlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failover already in progress"})
		return
	}

	plan.Status = "executing"
	failoverStore.Unlock()

	// Execute failover in background
	go func() {
		time.Sleep(30 * time.Second) // Simulate failover

		failoverStore.Lock()
		plan.Status = "failed-over"
		failoverStore.Unlock()
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Failover execution initiated",
		"plan_id": id,
	})
}

func executeFailback(c *gin.Context) {
	id := c.Param("id")

	failoverStore.Lock()
	plan, exists := failoverStore.plans[id]
	if !exists {
		failoverStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Failover plan not found"})
		return
	}

	if plan.Status != "failed-over" {
		failoverStore.Unlock()
		c.JSON(http.StatusBadRequest, gin.H{"error": "Plan must be in failed-over state to failback"})
		return
	}

	plan.Status = "failing-back"
	failoverStore.Unlock()

	// Execute failback in background
	go func() {
		time.Sleep(30 * time.Second) // Simulate failback

		failoverStore.Lock()
		plan.Status = "ready"
		failoverStore.Unlock()
	}()

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Failback execution initiated",
		"plan_id": id,
	})
}

// Dashboard handler
func getDashboard(c *gin.Context) {
	policyStore.RLock()
	activePolicies := 0
	for _, p := range policyStore.policies {
		if p.Status == "active" {
			activePolicies++
		}
	}
	totalPolicies := len(policyStore.policies)
	policyStore.RUnlock()

	siteStore.RLock()
	onlineSites := 0
	for _, s := range siteStore.sites {
		if s.Status == "online" {
			onlineSites++
		}
	}
	totalSites := len(siteStore.sites)
	siteStore.RUnlock()

	jobStore.RLock()
	runningJobs := 0
	for _, j := range jobStore.jobs {
		if j.Status == "running" {
			runningJobs++
		}
	}
	jobStore.RUnlock()

	rpStore.RLock()
	totalRecoveryPoints := len(rpStore.points)
	rpStore.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"policies": gin.H{
			"active": activePolicies,
			"total":  totalPolicies,
		},
		"sites": gin.H{
			"online": onlineSites,
			"total":  totalSites,
		},
		"jobs": gin.H{
			"running": runningJobs,
		},
		"recovery_points": totalRecoveryPoints,
	})
}

// Helper functions
func testSiteConnectivity(site *ReplicationSite) bool {
	// Simulate connectivity test
	time.Sleep(500 * time.Millisecond)
	return true
}

func createSyncJob(policy *ReplicationPolicy) *ReplicationJob {
	now := time.Now()
	job := &ReplicationJob{
		ID:         uuid.New().String(),
		PolicyID:   policy.ID,
		Type:       "sync",
		Status:     "running",
		BytesTotal: 1024 * 1024 * 100, // 100MB simulated
		StartedAt:  &now,
	}

	jobStore.Lock()
	jobStore.jobs[job.ID] = job
	jobStore.Unlock()

	return job
}

func executeSyncJob(job *ReplicationJob, policy *ReplicationPolicy) {
	log.Printf("Starting sync job %s for policy %s", job.ID, policy.ID)

	// Simulate sync progress
	for i := 0; i <= 100; i += 10 {
		time.Sleep(500 * time.Millisecond)

		jobStore.Lock()
		if job.Status == "cancelled" {
			jobStore.Unlock()
			return
		}
		job.Progress = i
		job.BytesSent = int64(float64(job.BytesTotal) * float64(i) / 100)
		jobStore.Unlock()
	}

	// Complete job
	jobStore.Lock()
	job.Status = "completed"
	now := time.Now()
	job.CompletedAt = &now
	job.Progress = 100
	job.BytesSent = job.BytesTotal
	jobStore.Unlock()

	// Update policy
	policyStore.Lock()
	policy.LastSyncTime = &now
	policy.BytesReplicated += job.BytesSent
	nextSync := now.Add(time.Duration(policy.RPOMinutes) * time.Minute)
	policy.NextSyncTime = &nextSync
	policy.UpdatedAt = now
	policyStore.Unlock()

	// Create recovery point
	rp := &RecoveryPoint{
		ID:         uuid.New().String(),
		PolicyID:   policy.ID,
		VMName:     policy.SourceVMName,
		SizeBytes:  job.BytesSent,
		Type:       "incremental",
		Consistent: true,
		CreatedAt:  now,
		ExpiresAt:  now.Add(time.Duration(policy.RetentionDays) * 24 * time.Hour),
	}

	rpStore.Lock()
	rpStore.points[rp.ID] = rp
	rpStore.Unlock()

	log.Printf("Sync job %s completed", job.ID)
}

func runSyncScheduler() {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		now := time.Now()

		policyStore.RLock()
		for _, policy := range policyStore.policies {
			if policy.Status == "active" && policy.NextSyncTime != nil && now.After(*policy.NextSyncTime) {
				// Create and execute sync job
				policyCopy := policy
				go func() {
					job := createSyncJob(policyCopy)
					executeSyncJob(job, policyCopy)
				}()
			}
		}
		policyStore.RUnlock()
	}
}

// JSON helper
func toJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
