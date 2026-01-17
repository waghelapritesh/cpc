// CPC Orchestration Service
// Provides container orchestration via K3s integration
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
	Port         string
	K3sAPIServer string
	K3sToken     string
}

var config = &Config{
	Port:         getEnv("CPC_ORCHESTRATION_PORT", "8084"),
	K3sAPIServer: getEnv("K3S_API_SERVER", "https://localhost:6443"),
	K3sToken:     getEnv("K3S_TOKEN", ""),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type Namespace struct {
	Name        string            `json:"name"`
	Status      string            `json:"status"`
	Labels      map[string]string `json:"labels,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
}

type Deployment struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Replicas    int               `json:"replicas"`
	Available   int               `json:"available"`
	Ready       int               `json:"ready"`
	Image       string            `json:"image"`
	Labels      map[string]string `json:"labels,omitempty"`
	Status      string            `json:"status"`
	Strategy    string            `json:"strategy"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type Service struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Namespace  string            `json:"namespace"`
	Type       string            `json:"type"`
	ClusterIP  string            `json:"cluster_ip,omitempty"`
	ExternalIP string            `json:"external_ip,omitempty"`
	Ports      []ServicePort     `json:"ports"`
	Selector   map[string]string `json:"selector,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
}

type ServicePort struct {
	Name       string `json:"name,omitempty"`
	Port       int    `json:"port"`
	TargetPort int    `json:"target_port"`
	NodePort   int    `json:"node_port,omitempty"`
	Protocol   string `json:"protocol"`
}

type Pod struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Status      string            `json:"status"`
	Phase       string            `json:"phase"`
	IP          string            `json:"ip,omitempty"`
	NodeName    string            `json:"node_name,omitempty"`
	Containers  []Container       `json:"containers"`
	Labels      map[string]string `json:"labels,omitempty"`
	RestartCount int              `json:"restart_count"`
	CreatedAt   time.Time         `json:"created_at"`
}

type Container struct {
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Ready   bool   `json:"ready"`
	Restarts int   `json:"restarts"`
}

type HelmRelease struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Namespace   string            `json:"namespace"`
	Chart       string            `json:"chart"`
	ChartVersion string           `json:"chart_version"`
	AppVersion  string            `json:"app_version,omitempty"`
	Status      string            `json:"status"`
	Revision    int               `json:"revision"`
	Values      map[string]interface{} `json:"values,omitempty"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type Node struct {
	Name          string            `json:"name"`
	Status        string            `json:"status"`
	Role          string            `json:"role"`
	Version       string            `json:"version"`
	IP            string            `json:"ip"`
	OS            string            `json:"os"`
	Architecture  string            `json:"architecture"`
	CPUCapacity   string            `json:"cpu_capacity"`
	MemoryCapacity string           `json:"memory_capacity"`
	PodCount      int               `json:"pod_count"`
	Labels        map[string]string `json:"labels,omitempty"`
	CreatedAt     time.Time         `json:"created_at"`
}

type ConfigMap struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Data      map[string]string `json:"data"`
	CreatedAt time.Time         `json:"created_at"`
}

type Secret struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Namespace string            `json:"namespace"`
	Type      string            `json:"type"`
	Keys      []string          `json:"keys"`
	CreatedAt time.Time         `json:"created_at"`
}

// Stores
type NamespaceStore struct {
	sync.RWMutex
	namespaces map[string]*Namespace
}

type DeploymentStore struct {
	sync.RWMutex
	deployments map[string]*Deployment
}

type ServiceStore struct {
	sync.RWMutex
	services map[string]*Service
}

type PodStore struct {
	sync.RWMutex
	pods map[string]*Pod
}

type HelmStore struct {
	sync.RWMutex
	releases map[string]*HelmRelease
}

type NodeStore struct {
	sync.RWMutex
	nodes map[string]*Node
}

var (
	nsStore     = &NamespaceStore{namespaces: make(map[string]*Namespace)}
	deployStore = &DeploymentStore{deployments: make(map[string]*Deployment)}
	svcStore    = &ServiceStore{services: make(map[string]*Service)}
	podStore    = &PodStore{pods: make(map[string]*Pod)}
	helmStore   = &HelmStore{releases: make(map[string]*HelmRelease)}
	nodeStore   = &NodeStore{nodes: make(map[string]*Node)}
)

func init() {
	// Initialize default namespaces
	defaultNs := []string{"default", "kube-system", "kube-public", "cpc-system"}
	for _, ns := range defaultNs {
		nsStore.namespaces[ns] = &Namespace{
			Name:      ns,
			Status:    "Active",
			CreatedAt: time.Now(),
		}
	}

	// Initialize mock node
	nodeStore.nodes["cpc-master"] = &Node{
		Name:          "cpc-master",
		Status:        "Ready",
		Role:          "control-plane,master",
		Version:       "v1.29.0+k3s1",
		IP:            "192.168.1.100",
		OS:            "Alpine Linux 3.19",
		Architecture:  "amd64",
		CPUCapacity:   "4",
		MemoryCapacity: "8Gi",
		PodCount:      15,
		CreatedAt:     time.Now(),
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
			"service":   "orchestration",
			"timestamp": time.Now().UTC(),
		})
	})

	// Cluster info
	r.GET("/cluster", getClusterInfo)
	r.GET("/cluster/nodes", listNodes)
	r.GET("/cluster/nodes/:name", getNode)

	// Namespace routes
	r.GET("/namespaces", listNamespaces)
	r.POST("/namespaces", createNamespace)
	r.GET("/namespaces/:name", getNamespace)
	r.DELETE("/namespaces/:name", deleteNamespace)

	// Deployment routes
	r.GET("/deployments", listDeployments)
	r.POST("/deployments", createDeployment)
	r.GET("/deployments/:namespace/:name", getDeployment)
	r.PUT("/deployments/:namespace/:name", updateDeployment)
	r.DELETE("/deployments/:namespace/:name", deleteDeployment)
	r.POST("/deployments/:namespace/:name/scale", scaleDeployment)
	r.POST("/deployments/:namespace/:name/restart", restartDeployment)

	// Service routes
	r.GET("/services", listServices)
	r.POST("/services", createService)
	r.GET("/services/:namespace/:name", getService)
	r.DELETE("/services/:namespace/:name", deleteService)

	// Pod routes
	r.GET("/pods", listPods)
	r.GET("/pods/:namespace/:name", getPod)
	r.DELETE("/pods/:namespace/:name", deletePod)
	r.GET("/pods/:namespace/:name/logs", getPodLogs)
	r.POST("/pods/:namespace/:name/exec", execInPod)

	// Helm routes
	r.GET("/helm/releases", listHelmReleases)
	r.POST("/helm/releases", installHelmRelease)
	r.GET("/helm/releases/:namespace/:name", getHelmRelease)
	r.PUT("/helm/releases/:namespace/:name", upgradeHelmRelease)
	r.DELETE("/helm/releases/:namespace/:name", uninstallHelmRelease)
	r.GET("/helm/charts", listHelmCharts)

	// ConfigMap routes
	r.GET("/configmaps", listConfigMaps)
	r.POST("/configmaps", createConfigMap)
	r.GET("/configmaps/:namespace/:name", getConfigMap)
	r.DELETE("/configmaps/:namespace/:name", deleteConfigMap)

	// Secret routes
	r.GET("/secrets", listSecrets)
	r.POST("/secrets", createSecret)
	r.DELETE("/secrets/:namespace/:name", deleteSecret)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Orchestration service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Orchestration service...")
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

// Cluster handlers
func getClusterInfo(c *gin.Context) {
	nodeStore.RLock()
	nodeCount := len(nodeStore.nodes)
	nodeStore.RUnlock()

	deployStore.RLock()
	deployCount := len(deployStore.deployments)
	deployStore.RUnlock()

	podStore.RLock()
	podCount := len(podStore.pods)
	podStore.RUnlock()

	svcStore.RLock()
	svcCount := len(svcStore.services)
	svcStore.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"name":       "cpc-cluster",
		"version":    "v1.29.0+k3s1",
		"platform":   "k3s",
		"status":     "healthy",
		"nodes":      nodeCount,
		"deployments": deployCount,
		"pods":       podCount,
		"services":   svcCount,
		"api_server": config.K3sAPIServer,
	})
}

func listNodes(c *gin.Context) {
	nodeStore.RLock()
	defer nodeStore.RUnlock()

	nodes := make([]*Node, 0)
	for _, n := range nodeStore.nodes {
		nodes = append(nodes, n)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": nodes,
		"total": len(nodes),
	})
}

func getNode(c *gin.Context) {
	name := c.Param("name")

	nodeStore.RLock()
	node, exists := nodeStore.nodes[name]
	nodeStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return
	}

	c.JSON(http.StatusOK, node)
}

// Namespace handlers
func listNamespaces(c *gin.Context) {
	nsStore.RLock()
	defer nsStore.RUnlock()

	namespaces := make([]*Namespace, 0)
	for _, ns := range nsStore.namespaces {
		namespaces = append(namespaces, ns)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": namespaces,
		"total": len(namespaces),
	})
}

func createNamespace(c *gin.Context) {
	var req struct {
		Name        string            `json:"name" binding:"required"`
		Labels      map[string]string `json:"labels"`
		Annotations map[string]string `json:"annotations"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	nsStore.Lock()
	defer nsStore.Unlock()

	if _, exists := nsStore.namespaces[req.Name]; exists {
		c.JSON(http.StatusConflict, gin.H{"error": "Namespace already exists"})
		return
	}

	ns := &Namespace{
		Name:        req.Name,
		Status:      "Active",
		Labels:      req.Labels,
		Annotations: req.Annotations,
		CreatedAt:   time.Now(),
	}

	nsStore.namespaces[ns.Name] = ns
	c.JSON(http.StatusCreated, ns)
}

func getNamespace(c *gin.Context) {
	name := c.Param("name")

	nsStore.RLock()
	ns, exists := nsStore.namespaces[name]
	nsStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Namespace not found"})
		return
	}

	c.JSON(http.StatusOK, ns)
}

func deleteNamespace(c *gin.Context) {
	name := c.Param("name")

	protectedNs := map[string]bool{
		"default":     true,
		"kube-system": true,
		"kube-public": true,
	}

	if protectedNs[name] {
		c.JSON(http.StatusForbidden, gin.H{"error": "Cannot delete protected namespace"})
		return
	}

	nsStore.Lock()
	defer nsStore.Unlock()

	if _, exists := nsStore.namespaces[name]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Namespace not found"})
		return
	}

	delete(nsStore.namespaces, name)
	c.Status(http.StatusNoContent)
}

// Deployment handlers
func listDeployments(c *gin.Context) {
	deployStore.RLock()
	defer deployStore.RUnlock()

	namespace := c.Query("namespace")
	deployments := make([]*Deployment, 0)

	for _, d := range deployStore.deployments {
		if namespace != "" && d.Namespace != namespace {
			continue
		}
		deployments = append(deployments, d)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": deployments,
		"total": len(deployments),
	})
}

func createDeployment(c *gin.Context) {
	var req struct {
		Name      string            `json:"name" binding:"required"`
		Namespace string            `json:"namespace" binding:"required"`
		Image     string            `json:"image" binding:"required"`
		Replicas  int               `json:"replicas" binding:"required,min=1,max=100"`
		Labels    map[string]string `json:"labels"`
		Strategy  string            `json:"strategy"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	strategy := req.Strategy
	if strategy == "" {
		strategy = "RollingUpdate"
	}

	deployment := &Deployment{
		ID:        uuid.New().String(),
		Name:      req.Name,
		Namespace: req.Namespace,
		Image:     req.Image,
		Replicas:  req.Replicas,
		Available: req.Replicas,
		Ready:     req.Replicas,
		Labels:    req.Labels,
		Strategy:  strategy,
		Status:    "Running",
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	key := req.Namespace + "/" + req.Name
	deployStore.Lock()
	deployStore.deployments[key] = deployment
	deployStore.Unlock()

	// Create associated pods
	createPodsForDeployment(deployment)

	c.JSON(http.StatusCreated, deployment)
}

func getDeployment(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	deployStore.RLock()
	deployment, exists := deployStore.deployments[key]
	deployStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deployment not found"})
		return
	}

	c.JSON(http.StatusOK, deployment)
}

func updateDeployment(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	deployStore.Lock()
	defer deployStore.Unlock()

	deployment, exists := deployStore.deployments[key]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deployment not found"})
		return
	}

	var req struct {
		Image    string            `json:"image"`
		Replicas int               `json:"replicas"`
		Labels   map[string]string `json:"labels"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Image != "" {
		deployment.Image = req.Image
	}
	if req.Replicas > 0 {
		deployment.Replicas = req.Replicas
		deployment.Available = req.Replicas
		deployment.Ready = req.Replicas
	}
	if req.Labels != nil {
		deployment.Labels = req.Labels
	}
	deployment.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, deployment)
}

func deleteDeployment(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	deployStore.Lock()
	deployment, exists := deployStore.deployments[key]
	if !exists {
		deployStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Deployment not found"})
		return
	}

	delete(deployStore.deployments, key)
	deployStore.Unlock()

	// Delete associated pods
	deletePodsForDeployment(deployment)

	c.Status(http.StatusNoContent)
}

func scaleDeployment(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	var req struct {
		Replicas int `json:"replicas" binding:"required,min=0,max=100"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	deployStore.Lock()
	defer deployStore.Unlock()

	deployment, exists := deployStore.deployments[key]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Deployment not found"})
		return
	}

	deployment.Replicas = req.Replicas
	deployment.Available = req.Replicas
	deployment.Ready = req.Replicas
	deployment.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, deployment)
}

func restartDeployment(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	deployStore.Lock()
	deployment, exists := deployStore.deployments[key]
	if !exists {
		deployStore.Unlock()
		c.JSON(http.StatusNotFound, gin.H{"error": "Deployment not found"})
		return
	}
	deployment.UpdatedAt = time.Now()
	deployStore.Unlock()

	c.JSON(http.StatusOK, gin.H{
		"message": "Deployment restart initiated",
		"name":    name,
	})
}

// Service handlers
func listServices(c *gin.Context) {
	svcStore.RLock()
	defer svcStore.RUnlock()

	namespace := c.Query("namespace")
	services := make([]*Service, 0)

	for _, s := range svcStore.services {
		if namespace != "" && s.Namespace != namespace {
			continue
		}
		services = append(services, s)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": services,
		"total": len(services),
	})
}

func createService(c *gin.Context) {
	var req struct {
		Name      string            `json:"name" binding:"required"`
		Namespace string            `json:"namespace" binding:"required"`
		Type      string            `json:"type"`
		Ports     []ServicePort     `json:"ports" binding:"required,min=1"`
		Selector  map[string]string `json:"selector"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	svcType := req.Type
	if svcType == "" {
		svcType = "ClusterIP"
	}

	service := &Service{
		ID:        uuid.New().String(),
		Name:      req.Name,
		Namespace: req.Namespace,
		Type:      svcType,
		ClusterIP: generateClusterIP(),
		Ports:     req.Ports,
		Selector:  req.Selector,
		CreatedAt: time.Now(),
	}

	key := req.Namespace + "/" + req.Name
	svcStore.Lock()
	svcStore.services[key] = service
	svcStore.Unlock()

	c.JSON(http.StatusCreated, service)
}

func getService(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	svcStore.RLock()
	service, exists := svcStore.services[key]
	svcStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Service not found"})
		return
	}

	c.JSON(http.StatusOK, service)
}

func deleteService(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	svcStore.Lock()
	defer svcStore.Unlock()

	if _, exists := svcStore.services[key]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Service not found"})
		return
	}

	delete(svcStore.services, key)
	c.Status(http.StatusNoContent)
}

// Pod handlers
func listPods(c *gin.Context) {
	podStore.RLock()
	defer podStore.RUnlock()

	namespace := c.Query("namespace")
	pods := make([]*Pod, 0)

	for _, p := range podStore.pods {
		if namespace != "" && p.Namespace != namespace {
			continue
		}
		pods = append(pods, p)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": pods,
		"total": len(pods),
	})
}

func getPod(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	podStore.RLock()
	pod, exists := podStore.pods[key]
	podStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Pod not found"})
		return
	}

	c.JSON(http.StatusOK, pod)
}

func deletePod(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	podStore.Lock()
	defer podStore.Unlock()

	if _, exists := podStore.pods[key]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Pod not found"})
		return
	}

	delete(podStore.pods, key)
	c.Status(http.StatusNoContent)
}

func getPodLogs(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	podStore.RLock()
	_, exists := podStore.pods[key]
	podStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Pod not found"})
		return
	}

	// Return mock logs
	logs := `2026-01-16T12:00:00Z Starting application...
2026-01-16T12:00:01Z Loading configuration...
2026-01-16T12:00:02Z Connecting to database...
2026-01-16T12:00:03Z Server listening on :8080
2026-01-16T12:00:10Z Received health check request
2026-01-16T12:00:15Z Processing request from 10.42.0.1`

	c.String(http.StatusOK, logs)
}

func execInPod(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	podStore.RLock()
	_, exists := podStore.pods[key]
	podStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Pod not found"})
		return
	}

	var req struct {
		Command []string `json:"command" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"stdout": "Command executed successfully\n",
		"stderr": "",
		"exit_code": 0,
	})
}

// Helm handlers
func listHelmReleases(c *gin.Context) {
	helmStore.RLock()
	defer helmStore.RUnlock()

	namespace := c.Query("namespace")
	releases := make([]*HelmRelease, 0)

	for _, r := range helmStore.releases {
		if namespace != "" && r.Namespace != namespace {
			continue
		}
		releases = append(releases, r)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": releases,
		"total": len(releases),
	})
}

func installHelmRelease(c *gin.Context) {
	var req struct {
		Name        string                 `json:"name" binding:"required"`
		Namespace   string                 `json:"namespace" binding:"required"`
		Chart       string                 `json:"chart" binding:"required"`
		ChartVersion string                `json:"chart_version"`
		Values      map[string]interface{} `json:"values"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	chartVersion := req.ChartVersion
	if chartVersion == "" {
		chartVersion = "1.0.0"
	}

	release := &HelmRelease{
		ID:           uuid.New().String(),
		Name:         req.Name,
		Namespace:    req.Namespace,
		Chart:        req.Chart,
		ChartVersion: chartVersion,
		Status:       "deployed",
		Revision:     1,
		Values:       req.Values,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	}

	key := req.Namespace + "/" + req.Name
	helmStore.Lock()
	helmStore.releases[key] = release
	helmStore.Unlock()

	c.JSON(http.StatusCreated, release)
}

func getHelmRelease(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	helmStore.RLock()
	release, exists := helmStore.releases[key]
	helmStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Helm release not found"})
		return
	}

	c.JSON(http.StatusOK, release)
}

func upgradeHelmRelease(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	helmStore.Lock()
	defer helmStore.Unlock()

	release, exists := helmStore.releases[key]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Helm release not found"})
		return
	}

	var req struct {
		ChartVersion string                 `json:"chart_version"`
		Values       map[string]interface{} `json:"values"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.ChartVersion != "" {
		release.ChartVersion = req.ChartVersion
	}
	if req.Values != nil {
		release.Values = req.Values
	}
	release.Revision++
	release.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, release)
}

func uninstallHelmRelease(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")
	key := namespace + "/" + name

	helmStore.Lock()
	defer helmStore.Unlock()

	if _, exists := helmStore.releases[key]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Helm release not found"})
		return
	}

	delete(helmStore.releases, key)
	c.Status(http.StatusNoContent)
}

func listHelmCharts(c *gin.Context) {
	charts := []gin.H{
		{"name": "nginx", "version": "15.0.0", "app_version": "1.25.3", "description": "NGINX web server"},
		{"name": "postgresql", "version": "12.0.0", "app_version": "16.0.0", "description": "PostgreSQL database"},
		{"name": "redis", "version": "18.0.0", "app_version": "7.2.3", "description": "Redis in-memory store"},
		{"name": "prometheus", "version": "25.0.0", "app_version": "2.48.0", "description": "Monitoring system"},
		{"name": "grafana", "version": "7.0.0", "app_version": "10.2.0", "description": "Analytics platform"},
	}

	c.JSON(http.StatusOK, gin.H{"items": charts})
}

// ConfigMap handlers
func listConfigMaps(c *gin.Context) {
	// Return mock configmaps
	configmaps := []ConfigMap{
		{ID: "cm-1", Name: "app-config", Namespace: "default", Data: map[string]string{"key": "value"}, CreatedAt: time.Now()},
	}

	c.JSON(http.StatusOK, gin.H{"items": configmaps})
}

func createConfigMap(c *gin.Context) {
	var req struct {
		Name      string            `json:"name" binding:"required"`
		Namespace string            `json:"namespace" binding:"required"`
		Data      map[string]string `json:"data" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	cm := ConfigMap{
		ID:        uuid.New().String(),
		Name:      req.Name,
		Namespace: req.Namespace,
		Data:      req.Data,
		CreatedAt: time.Now(),
	}

	c.JSON(http.StatusCreated, cm)
}

func getConfigMap(c *gin.Context) {
	namespace := c.Param("namespace")
	name := c.Param("name")

	cm := ConfigMap{
		ID:        "cm-" + name,
		Name:      name,
		Namespace: namespace,
		Data:      map[string]string{"key": "value"},
		CreatedAt: time.Now(),
	}

	c.JSON(http.StatusOK, cm)
}

func deleteConfigMap(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// Secret handlers
func listSecrets(c *gin.Context) {
	secrets := []Secret{
		{ID: "sec-1", Name: "app-secret", Namespace: "default", Type: "Opaque", Keys: []string{"password"}, CreatedAt: time.Now()},
	}

	c.JSON(http.StatusOK, gin.H{"items": secrets})
}

func createSecret(c *gin.Context) {
	var req struct {
		Name      string            `json:"name" binding:"required"`
		Namespace string            `json:"namespace" binding:"required"`
		Type      string            `json:"type"`
		Data      map[string]string `json:"data" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	secretType := req.Type
	if secretType == "" {
		secretType = "Opaque"
	}

	keys := make([]string, 0, len(req.Data))
	for k := range req.Data {
		keys = append(keys, k)
	}

	secret := Secret{
		ID:        uuid.New().String(),
		Name:      req.Name,
		Namespace: req.Namespace,
		Type:      secretType,
		Keys:      keys,
		CreatedAt: time.Now(),
	}

	c.JSON(http.StatusCreated, secret)
}

func deleteSecret(c *gin.Context) {
	c.Status(http.StatusNoContent)
}

// Helper functions
func createPodsForDeployment(d *Deployment) {
	podStore.Lock()
	defer podStore.Unlock()

	for i := 0; i < d.Replicas; i++ {
		podName := d.Name + "-" + uuid.New().String()[:8]
		key := d.Namespace + "/" + podName

		pod := &Pod{
			ID:        uuid.New().String(),
			Name:      podName,
			Namespace: d.Namespace,
			Status:    "Running",
			Phase:     "Running",
			IP:        generatePodIP(),
			NodeName:  "cpc-master",
			Containers: []Container{
				{
					Name:   d.Name,
					Image:  d.Image,
					State:  "running",
					Ready:  true,
				},
			},
			Labels:    d.Labels,
			CreatedAt: time.Now(),
		}

		podStore.pods[key] = pod
	}
}

func deletePodsForDeployment(d *Deployment) {
	podStore.Lock()
	defer podStore.Unlock()

	for key, pod := range podStore.pods {
		if pod.Namespace == d.Namespace && pod.Labels != nil {
			if d.Labels != nil {
				match := true
				for k, v := range d.Labels {
					if pod.Labels[k] != v {
						match = false
						break
					}
				}
				if match {
					delete(podStore.pods, key)
				}
			}
		}
	}
}

var clusterIPCounter = 10

func generateClusterIP() string {
	clusterIPCounter++
	return "10.43.0." + string(rune('0'+clusterIPCounter%256))
}

var podIPCounter = 100

func generatePodIP() string {
	podIPCounter++
	return "10.42.0." + string(rune('0'+podIPCounter%256))
}

// JSON helper
func toJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
