// CPC Alerting Service
// Manages alert rules and notifications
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
	Port             string
	AlertManagerURL  string
	SMTPHost         string
	SMTPPort         string
	SlackWebhookURL  string
}

var config = &Config{
	Port:            getEnv("CPC_ALERTING_PORT", "8086"),
	AlertManagerURL: getEnv("ALERTMANAGER_URL", "http://alertmanager:9093"),
	SMTPHost:        getEnv("SMTP_HOST", ""),
	SMTPPort:        getEnv("SMTP_PORT", "587"),
	SlackWebhookURL: getEnv("SLACK_WEBHOOK_URL", ""),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type AlertRule struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Expression  string            `json:"expression"`
	Severity    string            `json:"severity"`
	Duration    string            `json:"duration"`
	Annotations map[string]string `json:"annotations,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
	Enabled     bool              `json:"enabled"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
}

type Alert struct {
	ID          string            `json:"id"`
	RuleID      string            `json:"rule_id"`
	State       string            `json:"state"`
	Severity    string            `json:"severity"`
	Message     string            `json:"message"`
	Labels      map[string]string `json:"labels,omitempty"`
	StartedAt   time.Time         `json:"started_at"`
	ResolvedAt  *time.Time        `json:"resolved_at,omitempty"`
	Acknowledged bool             `json:"acknowledged"`
	AcknowledgedBy string         `json:"acknowledged_by,omitempty"`
}

type NotificationChannel struct {
	ID        string            `json:"id"`
	Name      string            `json:"name"`
	Type      string            `json:"type"`
	Config    map[string]string `json:"config"`
	Enabled   bool              `json:"enabled"`
	CreatedAt time.Time         `json:"created_at"`
}

// Stores
type AlertRuleStore struct {
	sync.RWMutex
	rules map[string]*AlertRule
}

type AlertStore struct {
	sync.RWMutex
	alerts map[string]*Alert
}

type ChannelStore struct {
	sync.RWMutex
	channels map[string]*NotificationChannel
}

var ruleStore = &AlertRuleStore{rules: make(map[string]*AlertRule)}
var alertStore = &AlertStore{alerts: make(map[string]*Alert)}
var channelStore = &ChannelStore{channels: make(map[string]*NotificationChannel)}

func init() {
	// Initialize default alert rules
	defaultRules := []*AlertRule{
		{
			ID:         "high-cpu",
			Name:       "High CPU Usage",
			Expression: "100 - (avg by (instance) (irate(node_cpu_seconds_total{mode=\"idle\"}[5m])) * 100) > 80",
			Severity:   "warning",
			Duration:   "5m",
			Enabled:    true,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		},
		{
			ID:         "high-memory",
			Name:       "High Memory Usage",
			Expression: "100 * (1 - node_memory_MemAvailable_bytes / node_memory_MemTotal_bytes) > 85",
			Severity:   "warning",
			Duration:   "5m",
			Enabled:    true,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		},
		{
			ID:         "disk-full",
			Name:       "Disk Space Critical",
			Expression: "(node_filesystem_avail_bytes / node_filesystem_size_bytes * 100) < 10",
			Severity:   "critical",
			Duration:   "5m",
			Enabled:    true,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		},
		{
			ID:         "vm-down",
			Name:       "VM Down",
			Expression: "libvirt_domain_info_state != 1",
			Severity:   "critical",
			Duration:   "1m",
			Enabled:    true,
			CreatedAt:  time.Now(),
			UpdatedAt:  time.Now(),
		},
	}

	for _, rule := range defaultRules {
		ruleStore.rules[rule.ID] = rule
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
			"service":   "alerting",
			"timestamp": time.Now().UTC(),
		})
	})

	// Alert rule routes
	r.GET("/rules", listRules)
	r.POST("/rules", createRule)
	r.GET("/rules/:id", getRule)
	r.PUT("/rules/:id", updateRule)
	r.DELETE("/rules/:id", deleteRule)
	r.POST("/rules/:id/enable", enableRule)
	r.POST("/rules/:id/disable", disableRule)

	// Alert routes
	r.GET("/alerts", listAlerts)
	r.GET("/alerts/:id", getAlert)
	r.POST("/alerts/:id/acknowledge", acknowledgeAlert)
	r.POST("/alerts/:id/silence", silenceAlert)

	// Notification channel routes
	r.GET("/channels", listChannels)
	r.POST("/channels", createChannel)
	r.GET("/channels/:id", getChannel)
	r.PUT("/channels/:id", updateChannel)
	r.DELETE("/channels/:id", deleteChannel)
	r.POST("/channels/:id/test", testChannel)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("Alerting service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down Alerting service...")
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

// Rule handlers
func listRules(c *gin.Context) {
	ruleStore.RLock()
	defer ruleStore.RUnlock()

	rules := make([]*AlertRule, 0, len(ruleStore.rules))
	for _, r := range ruleStore.rules {
		rules = append(rules, r)
	}

	c.JSON(http.StatusOK, gin.H{"items": rules})
}

func createRule(c *gin.Context) {
	var req struct {
		Name        string            `json:"name" binding:"required"`
		Expression  string            `json:"expression" binding:"required"`
		Severity    string            `json:"severity" binding:"required,oneof=critical warning info"`
		Duration    string            `json:"duration"`
		Annotations map[string]string `json:"annotations"`
		Labels      map[string]string `json:"labels"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Duration == "" {
		req.Duration = "5m"
	}

	rule := &AlertRule{
		ID:          uuid.New().String(),
		Name:        req.Name,
		Expression:  req.Expression,
		Severity:    req.Severity,
		Duration:    req.Duration,
		Annotations: req.Annotations,
		Labels:      req.Labels,
		Enabled:     true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	ruleStore.Lock()
	ruleStore.rules[rule.ID] = rule
	ruleStore.Unlock()

	c.JSON(http.StatusCreated, rule)
}

func getRule(c *gin.Context) {
	id := c.Param("id")

	ruleStore.RLock()
	rule, exists := ruleStore.rules[id]
	ruleStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	c.JSON(http.StatusOK, rule)
}

func updateRule(c *gin.Context) {
	id := c.Param("id")

	ruleStore.Lock()
	defer ruleStore.Unlock()

	rule, exists := ruleStore.rules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	var req struct {
		Name        string            `json:"name"`
		Expression  string            `json:"expression"`
		Severity    string            `json:"severity"`
		Duration    string            `json:"duration"`
		Annotations map[string]string `json:"annotations"`
		Labels      map[string]string `json:"labels"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		rule.Name = req.Name
	}
	if req.Expression != "" {
		rule.Expression = req.Expression
	}
	if req.Severity != "" {
		rule.Severity = req.Severity
	}
	if req.Duration != "" {
		rule.Duration = req.Duration
	}
	if req.Annotations != nil {
		rule.Annotations = req.Annotations
	}
	if req.Labels != nil {
		rule.Labels = req.Labels
	}
	rule.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, rule)
}

func deleteRule(c *gin.Context) {
	id := c.Param("id")

	ruleStore.Lock()
	defer ruleStore.Unlock()

	if _, exists := ruleStore.rules[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	delete(ruleStore.rules, id)
	c.Status(http.StatusNoContent)
}

func enableRule(c *gin.Context) {
	id := c.Param("id")

	ruleStore.Lock()
	defer ruleStore.Unlock()

	rule, exists := ruleStore.rules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	rule.Enabled = true
	rule.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, gin.H{"message": "Rule enabled"})
}

func disableRule(c *gin.Context) {
	id := c.Param("id")

	ruleStore.Lock()
	defer ruleStore.Unlock()

	rule, exists := ruleStore.rules[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Rule not found"})
		return
	}

	rule.Enabled = false
	rule.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, gin.H{"message": "Rule disabled"})
}

// Alert handlers
func listAlerts(c *gin.Context) {
	state := c.Query("state")
	severity := c.Query("severity")

	alertStore.RLock()
	defer alertStore.RUnlock()

	alerts := make([]*Alert, 0)
	for _, a := range alertStore.alerts {
		if state != "" && a.State != state {
			continue
		}
		if severity != "" && a.Severity != severity {
			continue
		}
		alerts = append(alerts, a)
	}

	c.JSON(http.StatusOK, gin.H{"items": alerts})
}

func getAlert(c *gin.Context) {
	id := c.Param("id")

	alertStore.RLock()
	alert, exists := alertStore.alerts[id]
	alertStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Alert not found"})
		return
	}

	c.JSON(http.StatusOK, alert)
}

func acknowledgeAlert(c *gin.Context) {
	id := c.Param("id")

	alertStore.Lock()
	defer alertStore.Unlock()

	alert, exists := alertStore.alerts[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Alert not found"})
		return
	}

	alert.Acknowledged = true
	// Would get from auth context
	alert.AcknowledgedBy = "admin"

	c.JSON(http.StatusOK, gin.H{"message": "Alert acknowledged"})
}

func silenceAlert(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		Duration string `json:"duration" binding:"required"`
		Comment  string `json:"comment"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	alertStore.RLock()
	_, exists := alertStore.alerts[id]
	alertStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Alert not found"})
		return
	}

	// TODO: Create silence in AlertManager

	c.JSON(http.StatusOK, gin.H{"message": "Alert silenced for " + req.Duration})
}

// Channel handlers
func listChannels(c *gin.Context) {
	channelStore.RLock()
	defer channelStore.RUnlock()

	channels := make([]*NotificationChannel, 0, len(channelStore.channels))
	for _, ch := range channelStore.channels {
		channels = append(channels, ch)
	}

	c.JSON(http.StatusOK, gin.H{"items": channels})
}

func createChannel(c *gin.Context) {
	var req struct {
		Name   string            `json:"name" binding:"required"`
		Type   string            `json:"type" binding:"required,oneof=email slack webhook pagerduty"`
		Config map[string]string `json:"config" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	channel := &NotificationChannel{
		ID:        uuid.New().String(),
		Name:      req.Name,
		Type:      req.Type,
		Config:    req.Config,
		Enabled:   true,
		CreatedAt: time.Now(),
	}

	channelStore.Lock()
	channelStore.channels[channel.ID] = channel
	channelStore.Unlock()

	c.JSON(http.StatusCreated, channel)
}

func getChannel(c *gin.Context) {
	id := c.Param("id")

	channelStore.RLock()
	channel, exists := channelStore.channels[id]
	channelStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Channel not found"})
		return
	}

	c.JSON(http.StatusOK, channel)
}

func updateChannel(c *gin.Context) {
	id := c.Param("id")

	channelStore.Lock()
	defer channelStore.Unlock()

	channel, exists := channelStore.channels[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Channel not found"})
		return
	}

	var req struct {
		Name    string            `json:"name"`
		Config  map[string]string `json:"config"`
		Enabled *bool             `json:"enabled"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Name != "" {
		channel.Name = req.Name
	}
	if req.Config != nil {
		channel.Config = req.Config
	}
	if req.Enabled != nil {
		channel.Enabled = *req.Enabled
	}

	c.JSON(http.StatusOK, channel)
}

func deleteChannel(c *gin.Context) {
	id := c.Param("id")

	channelStore.Lock()
	defer channelStore.Unlock()

	if _, exists := channelStore.channels[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Channel not found"})
		return
	}

	delete(channelStore.channels, id)
	c.Status(http.StatusNoContent)
}

func testChannel(c *gin.Context) {
	id := c.Param("id")

	channelStore.RLock()
	channel, exists := channelStore.channels[id]
	channelStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Channel not found"})
		return
	}

	// TODO: Actually send test notification based on channel type
	log.Printf("Testing channel %s of type %s", channel.Name, channel.Type)

	c.JSON(http.StatusOK, gin.H{"message": "Test notification sent"})
}
