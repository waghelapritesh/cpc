// CPC Public Gateway Service
// Provides hybrid cloud connectivity to AWS, Azure, and GCP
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
	Port string
}

var config = &Config{
	Port: getEnv("CPC_GATEWAY_PORT", "8082"),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// CloudProvider types
type ProviderType string

const (
	ProviderAWS   ProviderType = "aws"
	ProviderAzure ProviderType = "azure"
	ProviderGCP   ProviderType = "gcp"
)

// CloudConnection represents a connection to a public cloud
type CloudConnection struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Provider     ProviderType      `json:"provider"`
	Status       string            `json:"status"`
	Region       string            `json:"region"`
	Credentials  map[string]string `json:"-"` // Never expose credentials in JSON
	HasCreds     bool              `json:"has_credentials"`
	LastSync     *time.Time        `json:"last_sync,omitempty"`
	ResourceCount int              `json:"resource_count"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// CloudResource represents a resource in public cloud
type CloudResource struct {
	ID           string            `json:"id"`
	ConnectionID string            `json:"connection_id"`
	Provider     ProviderType      `json:"provider"`
	Type         string            `json:"type"`
	Name         string            `json:"name"`
	Region       string            `json:"region"`
	Status       string            `json:"status"`
	Properties   map[string]interface{} `json:"properties,omitempty"`
	Tags         map[string]string `json:"tags,omitempty"`
	SyncedAt     time.Time         `json:"synced_at"`
}

// MigrationJob represents a workload migration between clouds
type MigrationJob struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	SourceType      string       `json:"source_type"`
	SourceID        string       `json:"source_id"`
	TargetProvider  ProviderType `json:"target_provider"`
	TargetConnID    string       `json:"target_connection_id"`
	TargetRegion    string       `json:"target_region"`
	Status          string       `json:"status"`
	Progress        int          `json:"progress"`
	StartedAt       *time.Time   `json:"started_at,omitempty"`
	CompletedAt     *time.Time   `json:"completed_at,omitempty"`
	ErrorMessage    string       `json:"error_message,omitempty"`
	CreatedAt       time.Time    `json:"created_at"`
}

// Stores
type ConnectionStore struct {
	sync.RWMutex
	connections map[string]*CloudConnection
}

type ResourceStore struct {
	sync.RWMutex
	resources map[string]*CloudResource
}

type MigrationStore struct {
	sync.RWMutex
	jobs map[string]*MigrationJob
}

var (
	connStore = &ConnectionStore{connections: make(map[string]*CloudConnection)}
	resStore  = &ResourceStore{resources: make(map[string]*CloudResource)}
	migStore  = &MigrationStore{jobs: make(map[string]*MigrationJob)}
)

func main() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(loggerMiddleware())

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":    "healthy",
			"service":   "public-gateway",
			"timestamp": time.Now().UTC(),
		})
	})

	// Connection routes
	r.GET("/connections", listConnections)
	r.POST("/connections", createConnection)
	r.GET("/connections/:id", getConnection)
	r.PUT("/connections/:id", updateConnection)
	r.DELETE("/connections/:id", deleteConnection)
	r.POST("/connections/:id/test", testConnection)
	r.POST("/connections/:id/sync", syncConnection)

	// Resource routes
	r.GET("/resources", listResources)
	r.GET("/resources/:id", getResource)

	// Migration routes
	r.GET("/migrations", listMigrations)
	r.POST("/migrations", createMigration)
	r.GET("/migrations/:id", getMigration)
	r.POST("/migrations/:id/cancel", cancelMigration)
	r.DELETE("/migrations/:id", deleteMigration)

	// Provider-specific routes
	r.GET("/providers", listProviders)
	r.GET("/providers/:provider/regions", listRegions)
	r.GET("/providers/:provider/instance-types", listInstanceTypes)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Public Gateway service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Public Gateway service...")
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

// Connection handlers
func listConnections(c *gin.Context) {
	connStore.RLock()
	defer connStore.RUnlock()

	provider := c.Query("provider")
	connections := make([]*CloudConnection, 0)

	for _, conn := range connStore.connections {
		if provider != "" && string(conn.Provider) != provider {
			continue
		}
		connections = append(connections, conn)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": connections,
		"total": len(connections),
	})
}

func createConnection(c *gin.Context) {
	var req struct {
		Name        string            `json:"name" binding:"required"`
		Provider    ProviderType      `json:"provider" binding:"required,oneof=aws azure gcp"`
		Region      string            `json:"region" binding:"required"`
		Credentials map[string]string `json:"credentials" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Validate credentials based on provider
	if !validateCredentials(req.Provider, req.Credentials) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid credentials for provider"})
		return
	}

	conn := &CloudConnection{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Provider:    req.Provider,
		Region:      req.Region,
		Credentials: req.Credentials,
		HasCreds:    true,
		Status:      "pending",
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	connStore.Lock()
	connStore.connections[conn.ID] = conn
	connStore.Unlock()

	// Test connection in background
	go func() {
		if testCloudConnection(conn) {
			connStore.Lock()
			conn.Status = "connected"
			conn.UpdatedAt = time.Now()
			connStore.Unlock()
		} else {
			connStore.Lock()
			conn.Status = "error"
			conn.UpdatedAt = time.Now()
			connStore.Unlock()
		}
	}()

	c.JSON(http.StatusCreated, conn)
}

func getConnection(c *gin.Context) {
	id := c.Param("id")

	connStore.RLock()
	conn, exists := connStore.connections[id]
	connStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Connection not found"})
		return
	}

	c.JSON(http.StatusOK, conn)
}

func updateConnection(c *gin.Context) {
	id := c.Param("id")

	connStore.Lock()
	defer connStore.Unlock()

	conn, exists := connStore.connections[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Connection not found"})
		return
	}

	var req struct {
		Name        string            `json:"name"`
		Region      string            `json:"region"`
		Credentials map[string]string `json:"credentials"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		conn.Name = req.Name
	}
	if req.Region != "" {
		conn.Region = req.Region
	}
	if len(req.Credentials) > 0 {
		conn.Credentials = req.Credentials
		conn.Status = "pending"
	}
	conn.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, conn)
}

func deleteConnection(c *gin.Context) {
	id := c.Param("id")

	connStore.Lock()
	defer connStore.Unlock()

	if _, exists := connStore.connections[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Connection not found"})
		return
	}

	delete(connStore.connections, id)
	c.Status(http.StatusNoContent)
}

func testConnection(c *gin.Context) {
	id := c.Param("id")

	connStore.RLock()
	conn, exists := connStore.connections[id]
	connStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Connection not found"})
		return
	}

	success := testCloudConnection(conn)

	connStore.Lock()
	if success {
		conn.Status = "connected"
	} else {
		conn.Status = "error"
	}
	conn.UpdatedAt = time.Now()
	connStore.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"success": success,
		"status":  conn.Status,
	})
}

func syncConnection(c *gin.Context) {
	id := c.Param("id")

	connStore.RLock()
	conn, exists := connStore.connections[id]
	connStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Connection not found"})
		return
	}

	// Sync resources in background
	go syncCloudResources(conn)

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Sync initiated",
		"connection_id": id,
	})
}

// Resource handlers
func listResources(c *gin.Context) {
	resStore.RLock()
	defer resStore.RUnlock()

	connectionID := c.Query("connection_id")
	resourceType := c.Query("type")
	provider := c.Query("provider")

	resources := make([]*CloudResource, 0)
	for _, res := range resStore.resources {
		if connectionID != "" && res.ConnectionID != connectionID {
			continue
		}
		if resourceType != "" && res.Type != resourceType {
			continue
		}
		if provider != "" && string(res.Provider) != provider {
			continue
		}
		resources = append(resources, res)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": resources,
		"total": len(resources),
	})
}

func getResource(c *gin.Context) {
	id := c.Param("id")

	resStore.RLock()
	resource, exists := resStore.resources[id]
	resStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Resource not found"})
		return
	}

	c.JSON(http.StatusOK, resource)
}

// Migration handlers
func listMigrations(c *gin.Context) {
	migStore.RLock()
	defer migStore.RUnlock()

	status := c.Query("status")
	jobs := make([]*MigrationJob, 0)

	for _, job := range migStore.jobs {
		if status != "" && job.Status != status {
			continue
		}
		jobs = append(jobs, job)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": jobs,
		"total": len(jobs),
	})
}

func createMigration(c *gin.Context) {
	var req struct {
		Name           string       `json:"name" binding:"required"`
		SourceType     string       `json:"source_type" binding:"required,oneof=vm container image"`
		SourceID       string       `json:"source_id" binding:"required"`
		TargetProvider ProviderType `json:"target_provider" binding:"required"`
		TargetConnID   string       `json:"target_connection_id" binding:"required"`
		TargetRegion   string       `json:"target_region" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Verify target connection exists
	connStore.RLock()
	_, exists := connStore.connections[req.TargetConnID]
	connStore.RUnlock()

	if !exists {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Target connection not found"})
		return
	}

	job := &MigrationJob{
		ID:             uuid.New().String(),
		Name:           req.Name,
		SourceType:     req.SourceType,
		SourceID:       req.SourceID,
		TargetProvider: req.TargetProvider,
		TargetConnID:   req.TargetConnID,
		TargetRegion:   req.TargetRegion,
		Status:         "pending",
		Progress:       0,
		CreatedAt:      time.Now(),
	}

	migStore.Lock()
	migStore.jobs[job.ID] = job
	migStore.Unlock()

	// Start migration in background
	go executeMigration(job)

	c.JSON(http.StatusCreated, job)
}

func getMigration(c *gin.Context) {
	id := c.Param("id")

	migStore.RLock()
	job, exists := migStore.jobs[id]
	migStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Migration job not found"})
		return
	}

	c.JSON(http.StatusOK, job)
}

func cancelMigration(c *gin.Context) {
	id := c.Param("id")

	migStore.Lock()
	defer migStore.Unlock()

	job, exists := migStore.jobs[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Migration job not found"})
		return
	}

	if job.Status != "running" && job.Status != "pending" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot cancel migration in current state"})
		return
	}

	job.Status = "cancelled"

	c.JSON(http.StatusOK, job)
}

func deleteMigration(c *gin.Context) {
	id := c.Param("id")

	migStore.Lock()
	defer migStore.Unlock()

	job, exists := migStore.jobs[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Migration job not found"})
		return
	}

	if job.Status == "running" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot delete running migration"})
		return
	}

	delete(migStore.jobs, id)
	c.Status(http.StatusNoContent)
}

// Provider info handlers
func listProviders(c *gin.Context) {
	providers := []gin.H{
		{
			"id":          "aws",
			"name":        "Amazon Web Services",
			"description": "AWS cloud services",
			"regions":     []string{"us-east-1", "us-west-2", "eu-west-1", "ap-southeast-1"},
			"services":    []string{"EC2", "S3", "RDS", "Lambda"},
		},
		{
			"id":          "azure",
			"name":        "Microsoft Azure",
			"description": "Azure cloud services",
			"regions":     []string{"eastus", "westus2", "westeurope", "southeastasia"},
			"services":    []string{"VM", "Blob Storage", "SQL Database", "Functions"},
		},
		{
			"id":          "gcp",
			"name":        "Google Cloud Platform",
			"description": "GCP cloud services",
			"regions":     []string{"us-central1", "us-west1", "europe-west1", "asia-east1"},
			"services":    []string{"Compute Engine", "Cloud Storage", "Cloud SQL", "Cloud Functions"},
		},
	}

	c.JSON(http.StatusOK, gin.H{"items": providers})
}

func listRegions(c *gin.Context) {
	provider := c.Param("provider")

	regions := map[string][]gin.H{
		"aws": {
			{"id": "us-east-1", "name": "US East (N. Virginia)"},
			{"id": "us-west-2", "name": "US West (Oregon)"},
			{"id": "eu-west-1", "name": "Europe (Ireland)"},
			{"id": "ap-southeast-1", "name": "Asia Pacific (Singapore)"},
			{"id": "ap-south-1", "name": "Asia Pacific (Mumbai)"},
		},
		"azure": {
			{"id": "eastus", "name": "East US"},
			{"id": "westus2", "name": "West US 2"},
			{"id": "westeurope", "name": "West Europe"},
			{"id": "southeastasia", "name": "Southeast Asia"},
			{"id": "centralindia", "name": "Central India"},
		},
		"gcp": {
			{"id": "us-central1", "name": "Iowa"},
			{"id": "us-west1", "name": "Oregon"},
			{"id": "europe-west1", "name": "Belgium"},
			{"id": "asia-east1", "name": "Taiwan"},
			{"id": "asia-south1", "name": "Mumbai"},
		},
	}

	if r, ok := regions[provider]; ok {
		c.JSON(http.StatusOK, gin.H{"items": r})
	} else {
		c.JSON(http.StatusNotFound, gin.H{"error": "Provider not found"})
	}
}

func listInstanceTypes(c *gin.Context) {
	provider := c.Param("provider")

	instanceTypes := map[string][]gin.H{
		"aws": {
			{"id": "t3.micro", "vcpus": 2, "memory_gb": 1, "category": "General Purpose"},
			{"id": "t3.small", "vcpus": 2, "memory_gb": 2, "category": "General Purpose"},
			{"id": "t3.medium", "vcpus": 2, "memory_gb": 4, "category": "General Purpose"},
			{"id": "m5.large", "vcpus": 2, "memory_gb": 8, "category": "General Purpose"},
			{"id": "c5.large", "vcpus": 2, "memory_gb": 4, "category": "Compute Optimized"},
		},
		"azure": {
			{"id": "Standard_B1s", "vcpus": 1, "memory_gb": 1, "category": "General Purpose"},
			{"id": "Standard_B2s", "vcpus": 2, "memory_gb": 4, "category": "General Purpose"},
			{"id": "Standard_D2s_v3", "vcpus": 2, "memory_gb": 8, "category": "General Purpose"},
			{"id": "Standard_F2s_v2", "vcpus": 2, "memory_gb": 4, "category": "Compute Optimized"},
		},
		"gcp": {
			{"id": "e2-micro", "vcpus": 2, "memory_gb": 1, "category": "General Purpose"},
			{"id": "e2-small", "vcpus": 2, "memory_gb": 2, "category": "General Purpose"},
			{"id": "e2-medium", "vcpus": 2, "memory_gb": 4, "category": "General Purpose"},
			{"id": "n2-standard-2", "vcpus": 2, "memory_gb": 8, "category": "General Purpose"},
		},
	}

	if t, ok := instanceTypes[provider]; ok {
		c.JSON(http.StatusOK, gin.H{"items": t})
	} else {
		c.JSON(http.StatusNotFound, gin.H{"error": "Provider not found"})
	}
}

// Helper functions
func validateCredentials(provider ProviderType, creds map[string]string) bool {
	switch provider {
	case ProviderAWS:
		return creds["access_key_id"] != "" && creds["secret_access_key"] != ""
	case ProviderAzure:
		return creds["tenant_id"] != "" && creds["client_id"] != "" && creds["client_secret"] != ""
	case ProviderGCP:
		return creds["service_account_json"] != ""
	}
	return false
}

func testCloudConnection(conn *CloudConnection) bool {
	// Simulate connection test
	time.Sleep(500 * time.Millisecond)
	return true // In production, actually test the credentials
}

func syncCloudResources(conn *CloudConnection) {
	log.Printf("Syncing resources for connection %s", conn.ID)

	// Simulate resource discovery
	time.Sleep(2 * time.Second)

	// Add mock resources
	resources := generateMockResources(conn)

	resStore.Lock()
	for _, res := range resources {
		resStore.resources[res.ID] = res
	}
	resStore.Unlock()

	connStore.Lock()
	now := time.Now()
	conn.LastSync = &now
	conn.ResourceCount = len(resources)
	conn.UpdatedAt = now
	connStore.Unlock()

	log.Printf("Synced %d resources for connection %s", len(resources), conn.ID)
}

func generateMockResources(conn *CloudConnection) []*CloudResource {
	resources := make([]*CloudResource, 0)

	// Generate some mock VMs
	for i := 0; i < 3; i++ {
		resources = append(resources, &CloudResource{
			ID:           uuid.New().String(),
			ConnectionID: conn.ID,
			Provider:     conn.Provider,
			Type:         "vm",
			Name:         getResourceName(conn.Provider, "vm", i),
			Region:       conn.Region,
			Status:       "running",
			Properties: map[string]interface{}{
				"vcpus":     2,
				"memory_gb": 4,
			},
			Tags:     map[string]string{"env": "production"},
			SyncedAt: time.Now(),
		})
	}

	return resources
}

func getResourceName(provider ProviderType, resType string, index int) string {
	prefixes := map[ProviderType]string{
		ProviderAWS:   "i-",
		ProviderAzure: "vm-",
		ProviderGCP:   "instance-",
	}
	return prefixes[provider] + resType + "-" + uuid.New().String()[:8]
}

func executeMigration(job *MigrationJob) {
	log.Printf("Starting migration job %s", job.ID)

	migStore.Lock()
	now := time.Now()
	job.Status = "running"
	job.StartedAt = &now
	migStore.Unlock()

	// Simulate migration progress
	for i := 0; i <= 100; i += 10 {
		time.Sleep(1 * time.Second)

		migStore.Lock()
		if job.Status == "cancelled" {
			migStore.Unlock()
			return
		}
		job.Progress = i
		migStore.Unlock()
	}

	migStore.Lock()
	completed := time.Now()
	job.Status = "completed"
	job.CompletedAt = &completed
	job.Progress = 100
	migStore.Unlock()

	log.Printf("Migration job %s completed", job.ID)
}

// JSON helper for logging
func toJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
