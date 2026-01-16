// CPC Private Cloud Service
// Manages VM instances via CVP API
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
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
	Port:      getEnv("CPC_CLOUD_PORT", "8081"),
	CVPAPIUrl: getEnv("CVP_API_URL", "http://cvp-api:8080"),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Instance represents a cloud instance
type Instance struct {
	ID          string             `json:"id"`
	Name        string             `json:"name"`
	Status      string             `json:"status"`
	VCPUs       int                `json:"vcpus"`
	MemoryMB    int                `json:"memory_mb"`
	DiskGB      int                `json:"disk_gb"`
	Networks    []NetworkInterface `json:"networks"`
	ImageID     string             `json:"image_id,omitempty"`
	UserData    string             `json:"user_data,omitempty"`
	CreatedAt   time.Time          `json:"created_at"`
	UpdatedAt   time.Time          `json:"updated_at"`
	CVPVMId     string             `json:"cvp_vm_id,omitempty"`
	TenantID    string             `json:"tenant_id,omitempty"`
	Description string             `json:"description,omitempty"`
}

type NetworkInterface struct {
	ID         string `json:"id"`
	NetworkID  string `json:"network_id"`
	IPAddress  string `json:"ip_address"`
	MACAddress string `json:"mac_address"`
}

// Instance store (in-memory for now)
type InstanceStore struct {
	sync.RWMutex
	instances map[string]*Instance
}

var store = &InstanceStore{
	instances: make(map[string]*Instance),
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
			"service":   "private-cloud",
			"timestamp": time.Now().UTC(),
		})
	})

	// Instance routes
	r.GET("/instances", listInstances)
	r.POST("/instances", createInstance)
	r.GET("/instances/:id", getInstance)
	r.PUT("/instances/:id", updateInstance)
	r.DELETE("/instances/:id", deleteInstance)
	r.POST("/instances/:id/power", instancePower)
	r.GET("/instances/:id/console", getConsole)
	r.GET("/instances/:id/metrics", getInstanceMetrics)

	// Image routes
	r.GET("/images", listImages)
	r.POST("/images", uploadImage)

	// Flavor routes
	r.GET("/flavors", listFlavors)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Private Cloud service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Private Cloud service...")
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

// Instance handlers
func listInstances(c *gin.Context) {
	store.RLock()
	defer store.RUnlock()

	page := 1
	limit := 20
	status := c.Query("status")

	instances := make([]*Instance, 0)
	for _, inst := range store.instances {
		if status != "" && inst.Status != status {
			continue
		}
		instances = append(instances, inst)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": instances,
		"total": len(instances),
		"page":  page,
		"limit": limit,
	})
}

func createInstance(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		VCPUs       int    `json:"vcpus" binding:"required,min=1,max=128"`
		MemoryMB    int    `json:"memory_mb" binding:"required,min=512"`
		DiskGB      int    `json:"disk_gb" binding:"required,min=10"`
		NetworkID   string `json:"network_id"`
		ImageID     string `json:"image_id"`
		UserData    string `json:"user_data"`
		Description string `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	instance := &Instance{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Status:      "pending",
		VCPUs:       req.VCPUs,
		MemoryMB:    req.MemoryMB,
		DiskGB:      req.DiskGB,
		ImageID:     req.ImageID,
		UserData:    req.UserData,
		Description: req.Description,
		Networks:    []NetworkInterface{},
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	// Create VM via CVP API
	cvpVM, err := createCVPVM(instance)
	if err != nil {
		log.Printf("Failed to create CVP VM: %v", err)
		instance.Status = "error"
	} else {
		instance.CVPVMId = cvpVM.ID
		instance.Status = "running"
	}

	store.Lock()
	store.instances[instance.ID] = instance
	store.Unlock()

	c.JSON(http.StatusCreated, instance)
}

func getInstance(c *gin.Context) {
	id := c.Param("id")

	store.RLock()
	instance, exists := store.instances[id]
	store.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Instance not found"})
		return
	}

	c.JSON(http.StatusOK, instance)
}

func updateInstance(c *gin.Context) {
	id := c.Param("id")

	store.Lock()
	defer store.Unlock()

	instance, exists := store.instances[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Instance not found"})
		return
	}

	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		instance.Name = req.Name
	}
	if req.Description != "" {
		instance.Description = req.Description
	}
	instance.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, instance)
}

func deleteInstance(c *gin.Context) {
	id := c.Param("id")

	store.Lock()
	instance, exists := store.instances[id]
	if !exists {
		store.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Instance not found"})
		return
	}

	// Delete from CVP
	if instance.CVPVMId != "" {
		if err := deleteCVPVM(instance.CVPVMId); err != nil {
			log.Printf("Warning: Failed to delete CVP VM: %v", err)
		}
	}

	delete(store.instances, id)
	store.Unlock()

	c.Status(http.StatusNoContent)
}

func instancePower(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		Action string `json:"action" binding:"required,oneof=start stop restart force_stop"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	store.Lock()
	instance, exists := store.instances[id]
	if !exists {
		store.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Instance not found"})
		return
	}

	// Send power action to CVP
	if instance.CVPVMId != "" {
		if err := powerCVPVM(instance.CVPVMId, req.Action); err != nil {
			store.Unlock()
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
	}

	// Update status
	switch req.Action {
	case "start":
		instance.Status = "running"
	case "stop", "force_stop":
		instance.Status = "stopped"
	case "restart":
		instance.Status = "running"
	}
	instance.UpdatedAt = time.Now()
	store.Unlock()

	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("Power action %s initiated", req.Action)})
}

func getConsole(c *gin.Context) {
	id := c.Param("id")

	store.RLock()
	instance, exists := store.instances[id]
	store.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Instance not found"})
		return
	}

	// Get console URL from CVP
	consoleURL := fmt.Sprintf("%s/api/v1/vms/%s/console", config.CVPAPIUrl, instance.CVPVMId)

	c.JSON(http.StatusOK, gin.H{
		"console_url": consoleURL,
		"type":        "vnc",
	})
}

func getInstanceMetrics(c *gin.Context) {
	id := c.Param("id")

	store.RLock()
	_, exists := store.instances[id]
	store.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Instance not found"})
		return
	}

	// Return mock metrics
	c.JSON(http.StatusOK, gin.H{
		"cpu_percent":    25.5,
		"memory_percent": 45.2,
		"disk_read_mb":   100.5,
		"disk_write_mb":  50.2,
		"network_rx_mb":  200.0,
		"network_tx_mb":  150.0,
		"timestamp":      time.Now().UTC(),
	})
}

// Image handlers
func listImages(c *gin.Context) {
	images := []gin.H{
		{
			"id":         "ubuntu-22.04",
			"name":       "Ubuntu 22.04 LTS",
			"os_type":    "linux",
			"size_gb":    10,
			"created_at": time.Now().Add(-30 * 24 * time.Hour),
		},
		{
			"id":         "ubuntu-20.04",
			"name":       "Ubuntu 20.04 LTS",
			"os_type":    "linux",
			"size_gb":    10,
			"created_at": time.Now().Add(-60 * 24 * time.Hour),
		},
		{
			"id":         "centos-9",
			"name":       "CentOS Stream 9",
			"os_type":    "linux",
			"size_gb":    8,
			"created_at": time.Now().Add(-45 * 24 * time.Hour),
		},
		{
			"id":         "debian-12",
			"name":       "Debian 12 (Bookworm)",
			"os_type":    "linux",
			"size_gb":    6,
			"created_at": time.Now().Add(-15 * 24 * time.Hour),
		},
	}

	c.JSON(http.StatusOK, gin.H{"items": images})
}

func uploadImage(c *gin.Context) {
	c.JSON(http.StatusNotImplemented, gin.H{"error": "Image upload not yet implemented"})
}

// Flavor handlers
func listFlavors(c *gin.Context) {
	flavors := []gin.H{
		{"id": "small", "name": "Small", "vcpus": 1, "memory_mb": 1024, "disk_gb": 20},
		{"id": "medium", "name": "Medium", "vcpus": 2, "memory_mb": 2048, "disk_gb": 40},
		{"id": "large", "name": "Large", "vcpus": 4, "memory_mb": 4096, "disk_gb": 80},
		{"id": "xlarge", "name": "Extra Large", "vcpus": 8, "memory_mb": 8192, "disk_gb": 160},
		{"id": "2xlarge", "name": "2x Extra Large", "vcpus": 16, "memory_mb": 16384, "disk_gb": 320},
	}

	c.JSON(http.StatusOK, gin.H{"items": flavors})
}

// CVP API helpers
type CVPVM struct {
	ID string `json:"id"`
}

func createCVPVM(instance *Instance) (*CVPVM, error) {
	payload := map[string]interface{}{
		"name":      instance.Name,
		"vcpus":     instance.VCPUs,
		"memory_mb": instance.MemoryMB,
		"disks": []map[string]interface{}{
			{
				"size_gb": instance.DiskGB,
				"type":    "virtio",
			},
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	resp, err := http.Post(config.CVPAPIUrl+"/api/v1/vms", "application/json", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("CVP API error: %s", string(respBody))
	}

	var vm CVPVM
	if err := json.NewDecoder(resp.Body).Decode(&vm); err != nil {
		return nil, err
	}

	return &vm, nil
}

func deleteCVPVM(vmID string) error {
	req, err := http.NewRequest(http.MethodDelete, fmt.Sprintf("%s/api/v1/vms/%s", config.CVPAPIUrl, vmID), nil)
	if err != nil {
		return err
	}

	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to delete VM: status %d", resp.StatusCode)
	}

	return nil
}

func powerCVPVM(vmID string, action string) error {
	payload := map[string]string{"action": action}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	resp, err := http.Post(fmt.Sprintf("%s/api/v1/vms/%s/power", config.CVPAPIUrl, vmID), "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to execute power action: status %d", resp.StatusCode)
	}

	return nil
}
