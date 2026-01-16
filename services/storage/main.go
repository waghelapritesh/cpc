// CPC Storage Service
// Manages object storage (MinIO) and NFS exports
package main

import (
	"context"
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
	Port       string
	MinIOURL   string
	MinIOUser  string
	MinIOPass  string
	NFSDataDir string
}

var config = &Config{
	Port:       getEnv("CPC_STORAGE_PORT", "8089"),
	MinIOURL:   getEnv("MINIO_URL", "http://minio:9000"),
	MinIOUser:  getEnv("MINIO_ROOT_USER", "minioadmin"),
	MinIOPass:  getEnv("MINIO_ROOT_PASSWORD", "minioadmin"),
	NFSDataDir: getEnv("NFS_DATA_DIR", "/data/nfs"),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type Bucket struct {
	Name        string    `json:"name"`
	SizeBytes   int64     `json:"size_bytes"`
	ObjectCount int64     `json:"object_count"`
	Versioning  bool      `json:"versioning"`
	QuotaGB     int       `json:"quota_gb,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
}

type StorageObject struct {
	Key          string    `json:"key"`
	Size         int64     `json:"size"`
	LastModified time.Time `json:"last_modified"`
	ContentType  string    `json:"content_type"`
	ETag         string    `json:"etag,omitempty"`
}

type NFSExport struct {
	ID        string   `json:"id"`
	Path      string   `json:"path"`
	Clients   []string `json:"clients"`
	Options   string   `json:"options"`
	CreatedAt time.Time `json:"created_at"`
}

// Stores
type BucketStore struct {
	sync.RWMutex
	buckets map[string]*Bucket
	objects map[string][]StorageObject
}

type NFSStore struct {
	sync.RWMutex
	exports map[string]*NFSExport
}

var bucketStore = &BucketStore{
	buckets: make(map[string]*Bucket),
	objects: make(map[string][]StorageObject),
}

var nfsStore = &NFSStore{
	exports: make(map[string]*NFSExport),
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
			"service":   "storage",
			"timestamp": time.Now().UTC(),
		})
	})

	// Bucket routes
	r.GET("/buckets", listBuckets)
	r.POST("/buckets", createBucket)
	r.GET("/buckets/:name", getBucket)
	r.DELETE("/buckets/:name", deleteBucket)
	r.GET("/buckets/:name/objects", listObjects)
	r.DELETE("/buckets/:name/objects/*key", deleteObject)

	// NFS routes
	r.GET("/nfs/exports", listNFSExports)
	r.POST("/nfs/exports", createNFSExport)
	r.GET("/nfs/exports/:id", getNFSExport)
	r.DELETE("/nfs/exports/:id", deleteNFSExport)

	// Stats
	r.GET("/stats", getStorageStats)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Storage service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Storage service...")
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

// Bucket handlers
func listBuckets(c *gin.Context) {
	bucketStore.RLock()
	defer bucketStore.RUnlock()

	buckets := make([]*Bucket, 0, len(bucketStore.buckets))
	for _, b := range bucketStore.buckets {
		buckets = append(buckets, b)
	}

	c.JSON(http.StatusOK, gin.H{"items": buckets})
}

func createBucket(c *gin.Context) {
	var req struct {
		Name       string `json:"name" binding:"required,min=3,max=63"`
		Versioning bool   `json:"versioning"`
		QuotaGB    int    `json:"quota_gb"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	bucketStore.Lock()
	defer bucketStore.Unlock()

	if _, exists := bucketStore.buckets[req.Name]; exists {
		c.JSON(http.StatusConflict, gin.H{"error": "Bucket already exists"})
		return
	}

	bucket := &Bucket{
		Name:        req.Name,
		SizeBytes:   0,
		ObjectCount: 0,
		Versioning:  req.Versioning,
		QuotaGB:     req.QuotaGB,
		CreatedAt:   time.Now(),
	}

	bucketStore.buckets[req.Name] = bucket
	bucketStore.objects[req.Name] = []StorageObject{}

	c.JSON(http.StatusCreated, bucket)
}

func getBucket(c *gin.Context) {
	name := c.Param("name")

	bucketStore.RLock()
	bucket, exists := bucketStore.buckets[name]
	bucketStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bucket not found"})
		return
	}

	c.JSON(http.StatusOK, bucket)
}

func deleteBucket(c *gin.Context) {
	name := c.Param("name")

	bucketStore.Lock()
	defer bucketStore.Unlock()

	if _, exists := bucketStore.buckets[name]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bucket not found"})
		return
	}

	// Check if bucket is empty
	if len(bucketStore.objects[name]) > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "Bucket is not empty"})
		return
	}

	delete(bucketStore.buckets, name)
	delete(bucketStore.objects, name)

	c.Status(http.StatusNoContent)
}

func listObjects(c *gin.Context) {
	name := c.Param("name")
	prefix := c.Query("prefix")
	delimiter := c.DefaultQuery("delimiter", "/")

	bucketStore.RLock()
	defer bucketStore.RUnlock()

	if _, exists := bucketStore.buckets[name]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bucket not found"})
		return
	}

	objects := bucketStore.objects[name]
	filtered := make([]StorageObject, 0)

	for _, obj := range objects {
		if prefix == "" || len(obj.Key) >= len(prefix) && obj.Key[:len(prefix)] == prefix {
			filtered = append(filtered, obj)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items":        filtered,
		"prefix":       prefix,
		"delimiter":    delimiter,
		"is_truncated": false,
	})
}

func deleteObject(c *gin.Context) {
	bucketName := c.Param("name")
	key := c.Param("key")

	bucketStore.Lock()
	defer bucketStore.Unlock()

	objects, exists := bucketStore.objects[bucketName]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Bucket not found"})
		return
	}

	newObjects := make([]StorageObject, 0)
	found := false
	for _, obj := range objects {
		if obj.Key == key {
			found = true
			continue
		}
		newObjects = append(newObjects, obj)
	}

	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "Object not found"})
		return
	}

	bucketStore.objects[bucketName] = newObjects
	c.Status(http.StatusNoContent)
}

// NFS handlers
func listNFSExports(c *gin.Context) {
	nfsStore.RLock()
	defer nfsStore.RUnlock()

	exports := make([]*NFSExport, 0, len(nfsStore.exports))
	for _, e := range nfsStore.exports {
		exports = append(exports, e)
	}

	c.JSON(http.StatusOK, gin.H{"items": exports})
}

func createNFSExport(c *gin.Context) {
	var req struct {
		Path    string   `json:"path" binding:"required"`
		Clients []string `json:"clients" binding:"required"`
		Options string   `json:"options"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Options == "" {
		req.Options = "rw,sync,no_subtree_check"
	}

	nfsStore.Lock()
	defer nfsStore.Unlock()

	// Check for duplicate path
	for _, e := range nfsStore.exports {
		if e.Path == req.Path {
			c.JSON(http.StatusConflict, gin.H{"error": "Export path already exists"})
			return
		}
	}

	export := &NFSExport{
		ID:        uuid.New().String(),
		Path:      req.Path,
		Clients:   req.Clients,
		Options:   req.Options,
		CreatedAt: time.Now(),
	}

	nfsStore.exports[export.ID] = export

	// TODO: Actually create the NFS export via exportfs

	c.JSON(http.StatusCreated, export)
}

func getNFSExport(c *gin.Context) {
	id := c.Param("id")

	nfsStore.RLock()
	export, exists := nfsStore.exports[id]
	nfsStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Export not found"})
		return
	}

	c.JSON(http.StatusOK, export)
}

func deleteNFSExport(c *gin.Context) {
	id := c.Param("id")

	nfsStore.Lock()
	defer nfsStore.Unlock()

	if _, exists := nfsStore.exports[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Export not found"})
		return
	}

	delete(nfsStore.exports, id)

	// TODO: Actually remove the NFS export via exportfs

	c.Status(http.StatusNoContent)
}

// Stats handler
func getStorageStats(c *gin.Context) {
	bucketStore.RLock()
	nfsStore.RLock()
	defer bucketStore.RUnlock()
	defer nfsStore.RUnlock()

	totalSize := int64(0)
	totalObjects := int64(0)

	for _, bucket := range bucketStore.buckets {
		totalSize += bucket.SizeBytes
		totalObjects += bucket.ObjectCount
	}

	c.JSON(http.StatusOK, gin.H{
		"total_buckets":     len(bucketStore.buckets),
		"total_objects":     totalObjects,
		"total_size_bytes":  totalSize,
		"total_nfs_exports": len(nfsStore.exports),
		"minio_url":         config.MinIOURL,
		"timestamp":         time.Now().UTC(),
	})
}
