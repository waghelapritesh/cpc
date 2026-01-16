// CPC Network Service
// Manages SDN, virtual networks, load balancers, and firewalls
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
	Port     string
	OVSDBUrl string
}

var config = &Config{
	Port:     getEnv("CPC_NETWORK_PORT", "8090"),
	OVSDBUrl: getEnv("OVSDB_URL", "tcp:127.0.0.1:6640"),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type VirtualNetwork struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	CIDR       string   `json:"cidr"`
	Gateway    string   `json:"gateway"`
	DNSServers []string `json:"dns_servers"`
	VLANID     int      `json:"vlan_id,omitempty"`
	MTU        int      `json:"mtu"`
	Enabled    bool     `json:"enabled"`
	CreatedAt  time.Time `json:"created_at"`
}

type LoadBalancer struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	VIP         string       `json:"vip"`
	Algorithm   string       `json:"algorithm"`
	Backends    []Backend    `json:"backends"`
	HealthCheck *HealthCheck `json:"health_check,omitempty"`
	Enabled     bool         `json:"enabled"`
	CreatedAt   time.Time    `json:"created_at"`
}

type Backend struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
	Weight  int    `json:"weight"`
	Healthy bool   `json:"healthy"`
}

type HealthCheck struct {
	Protocol string `json:"protocol"`
	Port     int    `json:"port"`
	Path     string `json:"path,omitempty"`
	Interval string `json:"interval"`
	Timeout  string `json:"timeout"`
}

type FirewallRule struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Priority    int       `json:"priority"`
	Action      string    `json:"action"`
	Source      string    `json:"source"`
	Destination string    `json:"destination"`
	Protocol    string    `json:"protocol"`
	Port        string    `json:"port,omitempty"`
	Enabled     bool      `json:"enabled"`
	CreatedAt   time.Time `json:"created_at"`
}

// Stores
type NetworkStore struct {
	sync.RWMutex
	networks map[string]*VirtualNetwork
}

type LBStore struct {
	sync.RWMutex
	loadBalancers map[string]*LoadBalancer
}

type FWStore struct {
	sync.RWMutex
	rules map[string]*FirewallRule
}

var networkStore = &NetworkStore{networks: make(map[string]*VirtualNetwork)}
var lbStore = &LBStore{loadBalancers: make(map[string]*LoadBalancer)}
var fwStore = &FWStore{rules: make(map[string]*FirewallRule)}

func init() {
	// Initialize default network
	networkStore.networks["default"] = &VirtualNetwork{
		ID:         "default",
		Name:       "Default Network",
		CIDR:       "192.168.100.0/24",
		Gateway:    "192.168.100.1",
		DNSServers: []string{"8.8.8.8", "8.8.4.4"},
		MTU:        1500,
		Enabled:    true,
		CreatedAt:  time.Now(),
	}

	// Initialize default firewall rules
	defaultRules := []*FirewallRule{
		{ID: "allow-ssh", Name: "Allow SSH", Priority: 100, Action: "allow", Source: "any", Destination: "any", Protocol: "tcp", Port: "22", Enabled: true, CreatedAt: time.Now()},
		{ID: "allow-https", Name: "Allow HTTPS", Priority: 100, Action: "allow", Source: "any", Destination: "any", Protocol: "tcp", Port: "443", Enabled: true, CreatedAt: time.Now()},
		{ID: "allow-http", Name: "Allow HTTP", Priority: 100, Action: "allow", Source: "any", Destination: "any", Protocol: "tcp", Port: "80", Enabled: true, CreatedAt: time.Now()},
		{ID: "deny-all", Name: "Default Deny", Priority: 65535, Action: "deny", Source: "any", Destination: "any", Protocol: "any", Enabled: true, CreatedAt: time.Now()},
	}
	for _, rule := range defaultRules {
		fwStore.rules[rule.ID] = rule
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
			"service":   "network",
			"timestamp": time.Now().UTC(),
		})
	})

	// Virtual network routes
	r.GET("/virtual-networks", listNetworks)
	r.POST("/virtual-networks", createNetwork)
	r.GET("/virtual-networks/:id", getNetwork)
	r.PUT("/virtual-networks/:id", updateNetwork)
	r.DELETE("/virtual-networks/:id", deleteNetwork)

	// Load balancer routes
	r.GET("/load-balancers", listLoadBalancers)
	r.POST("/load-balancers", createLoadBalancer)
	r.GET("/load-balancers/:id", getLoadBalancer)
	r.PUT("/load-balancers/:id", updateLoadBalancer)
	r.DELETE("/load-balancers/:id", deleteLoadBalancer)

	// Firewall routes
	r.GET("/firewalls", listFirewallRules)
	r.POST("/firewalls", createFirewallRule)
	r.GET("/firewalls/:id", getFirewallRule)
	r.PUT("/firewalls/:id", updateFirewallRule)
	r.DELETE("/firewalls/:id", deleteFirewallRule)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Network service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Network service...")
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

// Network handlers
func listNetworks(c *gin.Context) {
	networkStore.RLock()
	defer networkStore.RUnlock()

	networks := make([]*VirtualNetwork, 0, len(networkStore.networks))
	for _, n := range networkStore.networks {
		networks = append(networks, n)
	}

	c.JSON(http.StatusOK, gin.H{"items": networks})
}

func createNetwork(c *gin.Context) {
	var req struct {
		Name       string   `json:"name" binding:"required"`
		CIDR       string   `json:"cidr" binding:"required"`
		Gateway    string   `json:"gateway"`
		DNSServers []string `json:"dns_servers"`
		VLANID     int      `json:"vlan_id"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	network := &VirtualNetwork{
		ID:         uuid.New().String(),
		Name:       req.Name,
		CIDR:       req.CIDR,
		Gateway:    req.Gateway,
		DNSServers: req.DNSServers,
		VLANID:     req.VLANID,
		MTU:        1500,
		Enabled:    true,
		CreatedAt:  time.Now(),
	}

	if network.DNSServers == nil {
		network.DNSServers = []string{"8.8.8.8"}
	}

	networkStore.Lock()
	networkStore.networks[network.ID] = network
	networkStore.Unlock()

	c.JSON(http.StatusCreated, network)
}

func getNetwork(c *gin.Context) {
	id := c.Param("id")

	networkStore.RLock()
	network, exists := networkStore.networks[id]
	networkStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Network not found"})
		return
	}

	c.JSON(http.StatusOK, network)
}

func updateNetwork(c *gin.Context) {
	id := c.Param("id")

	networkStore.Lock()
	defer networkStore.Unlock()

	network, exists := networkStore.networks[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Network not found"})
		return
	}

	var req struct {
		Name       string   `json:"name"`
		Gateway    string   `json:"gateway"`
		DNSServers []string `json:"dns_servers"`
		Enabled    *bool    `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		network.Name = req.Name
	}
	if req.Gateway != "" {
		network.Gateway = req.Gateway
	}
	if req.DNSServers != nil {
		network.DNSServers = req.DNSServers
	}
	if req.Enabled != nil {
		network.Enabled = *req.Enabled
	}

	c.JSON(http.StatusOK, network)
}

func deleteNetwork(c *gin.Context) {
	id := c.Param("id")

	if id == "default" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Cannot delete default network"})
		return
	}

	networkStore.Lock()
	defer networkStore.Unlock()

	if _, exists := networkStore.networks[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Network not found"})
		return
	}

	delete(networkStore.networks, id)
	c.Status(http.StatusNoContent)
}

// Load balancer handlers
func listLoadBalancers(c *gin.Context) {
	lbStore.RLock()
	defer lbStore.RUnlock()

	lbs := make([]*LoadBalancer, 0, len(lbStore.loadBalancers))
	for _, lb := range lbStore.loadBalancers {
		lbs = append(lbs, lb)
	}

	c.JSON(http.StatusOK, gin.H{"items": lbs})
}

func createLoadBalancer(c *gin.Context) {
	var req struct {
		Name        string       `json:"name" binding:"required"`
		VIP         string       `json:"vip" binding:"required"`
		Algorithm   string       `json:"algorithm"`
		Backends    []Backend    `json:"backends" binding:"required"`
		HealthCheck *HealthCheck `json:"health_check"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Algorithm == "" {
		req.Algorithm = "round_robin"
	}

	lb := &LoadBalancer{
		ID:          uuid.New().String(),
		Name:        req.Name,
		VIP:         req.VIP,
		Algorithm:   req.Algorithm,
		Backends:    req.Backends,
		HealthCheck: req.HealthCheck,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}

	lbStore.Lock()
	lbStore.loadBalancers[lb.ID] = lb
	lbStore.Unlock()

	c.JSON(http.StatusCreated, lb)
}

func getLoadBalancer(c *gin.Context) {
	id := c.Param("id")

	lbStore.RLock()
	lb, exists := lbStore.loadBalancers[id]
	lbStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Load balancer not found"})
		return
	}

	c.JSON(http.StatusOK, lb)
}

func updateLoadBalancer(c *gin.Context) {
	id := c.Param("id")

	lbStore.Lock()
	defer lbStore.Unlock()

	lb, exists := lbStore.loadBalancers[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Load balancer not found"})
		return
	}

	var req struct {
		Name        string       `json:"name"`
		Algorithm   string       `json:"algorithm"`
		Backends    []Backend    `json:"backends"`
		HealthCheck *HealthCheck `json:"health_check"`
		Enabled     *bool        `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		lb.Name = req.Name
	}
	if req.Algorithm != "" {
		lb.Algorithm = req.Algorithm
	}
	if req.Backends != nil {
		lb.Backends = req.Backends
	}
	if req.HealthCheck != nil {
		lb.HealthCheck = req.HealthCheck
	}
	if req.Enabled != nil {
		lb.Enabled = *req.Enabled
	}

	c.JSON(http.StatusOK, lb)
}

func deleteLoadBalancer(c *gin.Context) {
	id := c.Param("id")

	lbStore.Lock()
	defer lbStore.Unlock()

	if _, exists := lbStore.loadBalancers[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Load balancer not found"})
		return
	}

	delete(lbStore.loadBalancers, id)
	c.Status(http.StatusNoContent)
}

// Firewall handlers
func listFirewallRules(c *gin.Context) {
	fwStore.RLock()
	defer fwStore.RUnlock()

	rules := make([]*FirewallRule, 0, len(fwStore.rules))
	for _, r := range fwStore.rules {
		rules = append(rules, r)
	}

	c.JSON(http.StatusOK, gin.H{"items": rules})
}

func createFirewallRule(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		Priority    int    `json:"priority"`
		Action      string `json:"action" binding:"required,oneof=allow deny"`
		Source      string `json:"source" binding:"required"`
		Destination string `json:"destination" binding:"required"`
		Protocol    string `json:"protocol" binding:"required,oneof=tcp udp icmp any"`
		Port        string `json:"port"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Priority == 0 {
		req.Priority = 100
	}

	rule := &FirewallRule{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Priority:    req.Priority,
		Action:      req.Action,
		Source:      req.Source,
		Destination: req.Destination,
		Protocol:    req.Protocol,
		Port:        req.Port,
		Enabled:     true,
		CreatedAt:   time.Now(),
	}

	fwStore.Lock()
	fwStore.rules[rule.ID] = rule
	fwStore.Unlock()

	c.JSON(http.StatusCreated, rule)
}

func getFirewallRule(c *gin.Context) {
	id := c.Param("id")

	fwStore.RLock()
	rule, exists := fwStore.rules[id]
	fwStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	c.JSON(http.StatusOK, rule)
}

func updateFirewallRule(c *gin.Context) {
	id := c.Param("id")

	fwStore.Lock()
	defer fwStore.Unlock()

	rule, exists := fwStore.rules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	var req struct {
		Name     string `json:"name"`
		Priority int    `json:"priority"`
		Enabled  *bool  `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		rule.Name = req.Name
	}
	if req.Priority > 0 {
		rule.Priority = req.Priority
	}
	if req.Enabled != nil {
		rule.Enabled = *req.Enabled
	}

	c.JSON(http.StatusOK, rule)
}

func deleteFirewallRule(c *gin.Context) {
	id := c.Param("id")

	if id == "deny-all" {
		c.JSON(http.StatusForbidden, gin.H{"error": "Cannot delete default deny rule"})
		return
	}

	fwStore.Lock()
	defer fwStore.Unlock()

	if _, exists := fwStore.rules[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	delete(fwStore.rules, id)
	c.Status(http.StatusNoContent)
}
