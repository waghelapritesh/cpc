// CPC SIEM Service
// Security Information and Event Management with Wazuh integration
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
	Port       string
	WazuhURL   string
	WazuhUser  string
	WazuhPass  string
}

var config = &Config{
	Port:      getEnv("CPC_SIEM_PORT", "8087"),
	WazuhURL:  getEnv("WAZUH_URL", "https://localhost:55000"),
	WazuhUser: getEnv("WAZUH_USER", "wazuh"),
	WazuhPass: getEnv("WAZUH_PASS", ""),
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// Models
type SecurityEvent struct {
	ID          string            `json:"id"`
	Timestamp   time.Time         `json:"timestamp"`
	AgentID     string            `json:"agent_id"`
	AgentName   string            `json:"agent_name"`
	RuleID      string            `json:"rule_id"`
	RuleLevel   int               `json:"rule_level"`
	RuleDesc    string            `json:"rule_description"`
	Category    string            `json:"category"`
	Source      string            `json:"source"`
	SourceIP    string            `json:"source_ip,omitempty"`
	DestIP      string            `json:"dest_ip,omitempty"`
	User        string            `json:"user,omitempty"`
	Process     string            `json:"process,omitempty"`
	File        string            `json:"file,omitempty"`
	RawLog      string            `json:"raw_log,omitempty"`
	Labels      map[string]string `json:"labels,omitempty"`
}

type Agent struct {
	ID            string    `json:"id"`
	Name          string    `json:"name"`
	IP            string    `json:"ip"`
	Status        string    `json:"status"`
	OS            string    `json:"os"`
	Version       string    `json:"version"`
	LastKeepAlive time.Time `json:"last_keepalive"`
	Group         string    `json:"group,omitempty"`
	RegisteredAt  time.Time `json:"registered_at"`
}

type Rule struct {
	ID          string   `json:"id"`
	Level       int      `json:"level"`
	Description string   `json:"description"`
	Category    string   `json:"category"`
	Groups      []string `json:"groups"`
	Mitre       []string `json:"mitre,omitempty"`
	Enabled     bool     `json:"enabled"`
}

type Alert struct {
	ID          string    `json:"id"`
	Timestamp   time.Time `json:"timestamp"`
	Severity    string    `json:"severity"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Source      string    `json:"source"`
	AgentID     string    `json:"agent_id,omitempty"`
	RuleID      string    `json:"rule_id,omitempty"`
	Status      string    `json:"status"`
	Assignee    string    `json:"assignee,omitempty"`
	AckAt       *time.Time `json:"acknowledged_at,omitempty"`
	ResolvedAt  *time.Time `json:"resolved_at,omitempty"`
}

type ComplianceReport struct {
	ID          string    `json:"id"`
	Framework   string    `json:"framework"`
	Name        string    `json:"name"`
	Score       float64   `json:"score"`
	PassedCount int       `json:"passed_count"`
	FailedCount int       `json:"failed_count"`
	TotalChecks int       `json:"total_checks"`
	GeneratedAt time.Time `json:"generated_at"`
	Status      string    `json:"status"`
}

type ThreatIntel struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Value       string    `json:"value"`
	Confidence  int       `json:"confidence"`
	Severity    string    `json:"severity"`
	Source      string    `json:"source"`
	Description string    `json:"description,omitempty"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	Active      bool      `json:"active"`
}

type IncidentResponse struct {
	ID          string    `json:"id"`
	AlertID     string    `json:"alert_id"`
	Title       string    `json:"title"`
	Severity    string    `json:"severity"`
	Status      string    `json:"status"`
	PlaybookID  string    `json:"playbook_id,omitempty"`
	Assignee    string    `json:"assignee,omitempty"`
	Actions     []IRAction `json:"actions"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	ClosedAt    *time.Time `json:"closed_at,omitempty"`
}

type IRAction struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	Result      string    `json:"result,omitempty"`
	ExecutedAt  *time.Time `json:"executed_at,omitempty"`
}

// Stores
type EventStore struct {
	sync.RWMutex
	events []*SecurityEvent
}

type AgentStore struct {
	sync.RWMutex
	agents map[string]*Agent
}

type AlertStore struct {
	sync.RWMutex
	alerts map[string]*Alert
}

type IncidentStore struct {
	sync.RWMutex
	incidents map[string]*IncidentResponse
}

type ThreatStore struct {
	sync.RWMutex
	threats map[string]*ThreatIntel
}

var (
	eventStore    = &EventStore{events: make([]*SecurityEvent, 0)}
	agentStore    = &AgentStore{agents: make(map[string]*Agent)}
	alertStore    = &AlertStore{alerts: make(map[string]*Alert)}
	incidentStore = &IncidentStore{incidents: make(map[string]*IncidentResponse)}
	threatStore   = &ThreatStore{threats: make(map[string]*ThreatIntel)}
)

func init() {
	// Initialize mock agents
	agentStore.agents["001"] = &Agent{
		ID:            "001",
		Name:          "cvp-host-01",
		IP:            "192.168.1.100",
		Status:        "active",
		OS:            "CVP Linux 6.6",
		Version:       "4.7.0",
		LastKeepAlive: time.Now(),
		Group:         "hypervisors",
		RegisteredAt:  time.Now().Add(-30 * 24 * time.Hour),
	}
	agentStore.agents["002"] = &Agent{
		ID:            "002",
		Name:          "cpc-appliance",
		IP:            "192.168.1.101",
		Status:        "active",
		OS:            "Alpine Linux 3.19",
		Version:       "4.7.0",
		LastKeepAlive: time.Now(),
		Group:         "appliances",
		RegisteredAt:  time.Now().Add(-15 * 24 * time.Hour),
	}

	// Initialize some mock events
	generateMockEvents()

	// Initialize some threat intel
	threatStore.threats["ioc-001"] = &ThreatIntel{
		ID:          "ioc-001",
		Type:        "ip",
		Value:       "185.220.101.1",
		Confidence:  90,
		Severity:    "high",
		Source:      "TOR Exit Node List",
		Description: "Known TOR exit node",
		FirstSeen:   time.Now().Add(-7 * 24 * time.Hour),
		LastSeen:    time.Now(),
		Active:      true,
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
			"service":   "siem",
			"timestamp": time.Now().UTC(),
		})
	})

	// Dashboard
	r.GET("/dashboard", getDashboard)
	r.GET("/dashboard/events-timeline", getEventsTimeline)

	// Event routes
	r.GET("/events", listEvents)
	r.GET("/events/:id", getEvent)
	r.POST("/events/search", searchEvents)

	// Agent routes
	r.GET("/agents", listAgents)
	r.GET("/agents/:id", getAgent)
	r.POST("/agents", registerAgent)
	r.DELETE("/agents/:id", removeAgent)
	r.GET("/agents/:id/events", getAgentEvents)

	// Alert routes
	r.GET("/alerts", listAlerts)
	r.GET("/alerts/:id", getAlert)
	r.PUT("/alerts/:id", updateAlert)
	r.POST("/alerts/:id/acknowledge", acknowledgeAlert)
	r.POST("/alerts/:id/resolve", resolveAlert)
	r.POST("/alerts/:id/escalate", escalateAlert)

	// Rule routes
	r.GET("/rules", listRules)
	r.GET("/rules/:id", getRule)
	r.PUT("/rules/:id", updateRule)

	// Compliance routes
	r.GET("/compliance/reports", listComplianceReports)
	r.POST("/compliance/reports", generateComplianceReport)
	r.GET("/compliance/reports/:id", getComplianceReport)
	r.GET("/compliance/frameworks", listFrameworks)

	// Threat Intel routes
	r.GET("/threat-intel", listThreatIntel)
	r.POST("/threat-intel", addThreatIntel)
	r.GET("/threat-intel/:id", getThreatIntel)
	r.DELETE("/threat-intel/:id", deleteThreatIntel)
	r.POST("/threat-intel/check", checkThreatIntel)

	// Incident Response routes
	r.GET("/incidents", listIncidents)
	r.POST("/incidents", createIncident)
	r.GET("/incidents/:id", getIncident)
	r.PUT("/incidents/:id", updateIncident)
	r.POST("/incidents/:id/actions", addIncidentAction)
	r.POST("/incidents/:id/close", closeIncident)

	// File Integrity routes
	r.GET("/fim/events", listFIMEvents)
	r.GET("/fim/monitored-files", listMonitoredFiles)

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	// Start background event generator for demo
	go generatePeriodicEvents()

	go func() {
		log.Printf("SIEM service starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down SIEM service...")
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
	eventStore.RLock()
	totalEvents := len(eventStore.events)
	var criticalEvents, highEvents, mediumEvents, lowEvents int
	for _, e := range eventStore.events {
		switch {
		case e.RuleLevel >= 12:
			criticalEvents++
		case e.RuleLevel >= 8:
			highEvents++
		case e.RuleLevel >= 4:
			mediumEvents++
		default:
			lowEvents++
		}
	}
	eventStore.RUnlock()

	agentStore.RLock()
	totalAgents := len(agentStore.agents)
	activeAgents := 0
	for _, a := range agentStore.agents {
		if a.Status == "active" {
			activeAgents++
		}
	}
	agentStore.RUnlock()

	alertStore.RLock()
	openAlerts := 0
	for _, a := range alertStore.alerts {
		if a.Status == "open" {
			openAlerts++
		}
	}
	alertStore.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"events": gin.H{
			"total":    totalEvents,
			"critical": criticalEvents,
			"high":     highEvents,
			"medium":   mediumEvents,
			"low":      lowEvents,
		},
		"agents": gin.H{
			"total":  totalAgents,
			"active": activeAgents,
		},
		"alerts": gin.H{
			"open": openAlerts,
		},
		"last_updated": time.Now().UTC(),
	})
}

func getEventsTimeline(c *gin.Context) {
	eventStore.RLock()
	defer eventStore.RUnlock()

	// Group events by hour for last 24 hours
	timeline := make(map[string]int)
	now := time.Now()
	for i := 0; i < 24; i++ {
		hour := now.Add(-time.Duration(i) * time.Hour).Format("2006-01-02T15:00")
		timeline[hour] = 0
	}

	for _, e := range eventStore.events {
		hour := e.Timestamp.Format("2006-01-02T15:00")
		if _, exists := timeline[hour]; exists {
			timeline[hour]++
		}
	}

	c.JSON(http.StatusOK, timeline)
}

// Event handlers
func listEvents(c *gin.Context) {
	eventStore.RLock()
	defer eventStore.RUnlock()

	limit := 100
	offset := 0
	agentID := c.Query("agent_id")
	category := c.Query("category")
	minLevel := 0

	events := make([]*SecurityEvent, 0)
	for i := len(eventStore.events) - 1; i >= 0 && len(events) < limit; i-- {
		e := eventStore.events[i]
		if agentID != "" && e.AgentID != agentID {
			continue
		}
		if category != "" && e.Category != category {
			continue
		}
		if e.RuleLevel < minLevel {
			continue
		}
		if offset > 0 {
			offset--
			continue
		}
		events = append(events, e)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": events,
		"total": len(eventStore.events),
	})
}

func getEvent(c *gin.Context) {
	id := c.Param("id")

	eventStore.RLock()
	defer eventStore.RUnlock()

	for _, e := range eventStore.events {
		if e.ID == id {
			c.JSON(http.StatusOK, e)
			return
		}
	}

	c.JSON(http.StatusNotFound, gin.H{"error": "Event not found"})
}

func searchEvents(c *gin.Context) {
	var req struct {
		Query     string    `json:"query"`
		StartTime time.Time `json:"start_time"`
		EndTime   time.Time `json:"end_time"`
		AgentIDs  []string  `json:"agent_ids"`
		MinLevel  int       `json:"min_level"`
		Limit     int       `json:"limit"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Limit == 0 {
		req.Limit = 100
	}

	eventStore.RLock()
	defer eventStore.RUnlock()

	events := make([]*SecurityEvent, 0)
	for _, e := range eventStore.events {
		if len(events) >= req.Limit {
			break
		}
		if !req.StartTime.IsZero() && e.Timestamp.Before(req.StartTime) {
			continue
		}
		if !req.EndTime.IsZero() && e.Timestamp.After(req.EndTime) {
			continue
		}
		if len(req.AgentIDs) > 0 {
			found := false
			for _, aid := range req.AgentIDs {
				if e.AgentID == aid {
					found = true
					break
				}
			}
			if !found {
				continue
			}
		}
		if e.RuleLevel < req.MinLevel {
			continue
		}
		events = append(events, e)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": events,
		"total": len(events),
	})
}

// Agent handlers
func listAgents(c *gin.Context) {
	agentStore.RLock()
	defer agentStore.RUnlock()

	status := c.Query("status")
	agents := make([]*Agent, 0)

	for _, a := range agentStore.agents {
		if status != "" && a.Status != status {
			continue
		}
		agents = append(agents, a)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": agents,
		"total": len(agents),
	})
}

func getAgent(c *gin.Context) {
	id := c.Param("id")

	agentStore.RLock()
	agent, exists := agentStore.agents[id]
	agentStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	c.JSON(http.StatusOK, agent)
}

func registerAgent(c *gin.Context) {
	var req struct {
		Name  string `json:"name" binding:"required"`
		IP    string `json:"ip" binding:"required"`
		Group string `json:"group"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	agent := &Agent{
		ID:            uuid.New().String()[:3],
		Name:          req.Name,
		IP:            req.IP,
		Status:        "pending",
		Group:         req.Group,
		RegisteredAt:  time.Now(),
		LastKeepAlive: time.Now(),
	}

	agentStore.Lock()
	agentStore.agents[agent.ID] = agent
	agentStore.Unlock()

	c.JSON(http.StatusCreated, agent)
}

func removeAgent(c *gin.Context) {
	id := c.Param("id")

	agentStore.Lock()
	defer agentStore.Unlock()

	if _, exists := agentStore.agents[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	delete(agentStore.agents, id)
	c.Status(http.StatusNoContent)
}

func getAgentEvents(c *gin.Context) {
	id := c.Param("id")

	agentStore.RLock()
	_, exists := agentStore.agents[id]
	agentStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Agent not found"})
		return
	}

	eventStore.RLock()
	defer eventStore.RUnlock()

	events := make([]*SecurityEvent, 0)
	for _, e := range eventStore.events {
		if e.AgentID == id {
			events = append(events, e)
			if len(events) >= 100 {
				break
			}
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": events,
		"total": len(events),
	})
}

// Alert handlers
func listAlerts(c *gin.Context) {
	alertStore.RLock()
	defer alertStore.RUnlock()

	status := c.Query("status")
	severity := c.Query("severity")
	alerts := make([]*Alert, 0)

	for _, a := range alertStore.alerts {
		if status != "" && a.Status != status {
			continue
		}
		if severity != "" && a.Severity != severity {
			continue
		}
		alerts = append(alerts, a)
	}

	// Sort by timestamp descending
	sort.Slice(alerts, func(i, j int) bool {
		return alerts[i].Timestamp.After(alerts[j].Timestamp)
	})

	c.JSON(http.StatusOK, gin.H{
		"items": alerts,
		"total": len(alerts),
	})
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

func updateAlert(c *gin.Context) {
	id := c.Param("id")

	alertStore.Lock()
	defer alertStore.Unlock()

	alert, exists := alertStore.alerts[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Alert not found"})
		return
	}

	var req struct {
		Status   string `json:"status"`
		Assignee string `json:"assignee"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Status != "" {
		alert.Status = req.Status
	}
	if req.Assignee != "" {
		alert.Assignee = req.Assignee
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

	now := time.Now()
	alert.Status = "acknowledged"
	alert.AckAt = &now

	c.JSON(http.StatusOK, alert)
}

func resolveAlert(c *gin.Context) {
	id := c.Param("id")

	alertStore.Lock()
	defer alertStore.Unlock()

	alert, exists := alertStore.alerts[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Alert not found"})
		return
	}

	now := time.Now()
	alert.Status = "resolved"
	alert.ResolvedAt = &now

	c.JSON(http.StatusOK, alert)
}

func escalateAlert(c *gin.Context) {
	id := c.Param("id")

	alertStore.RLock()
	alert, exists := alertStore.alerts[id]
	alertStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Alert not found"})
		return
	}

	// Create incident from alert
	incident := &IncidentResponse{
		ID:        uuid.New().String(),
		AlertID:   alert.ID,
		Title:     alert.Title,
		Severity:  alert.Severity,
		Status:    "open",
		Actions:   []IRAction{},
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	incidentStore.Lock()
	incidentStore.incidents[incident.ID] = incident
	incidentStore.Unlock()

	c.JSON(http.StatusCreated, incident)
}

// Rule handlers
func listRules(c *gin.Context) {
	rules := []Rule{
		{ID: "100001", Level: 3, Description: "Successful login", Category: "authentication", Groups: []string{"authentication", "login"}, Enabled: true},
		{ID: "100002", Level: 5, Description: "Failed login attempt", Category: "authentication", Groups: []string{"authentication", "login_failure"}, Enabled: true},
		{ID: "100003", Level: 10, Description: "Multiple failed logins", Category: "authentication", Groups: []string{"authentication", "brute_force"}, Mitre: []string{"T1110"}, Enabled: true},
		{ID: "100004", Level: 12, Description: "Privilege escalation detected", Category: "privilege_escalation", Groups: []string{"privilege_escalation"}, Mitre: []string{"T1068"}, Enabled: true},
		{ID: "100005", Level: 8, Description: "File integrity violation", Category: "file_integrity", Groups: []string{"fim"}, Enabled: true},
		{ID: "100006", Level: 15, Description: "Rootkit detected", Category: "malware", Groups: []string{"rootkit"}, Mitre: []string{"T1014"}, Enabled: true},
	}

	c.JSON(http.StatusOK, gin.H{"items": rules})
}

func getRule(c *gin.Context) {
	id := c.Param("id")

	rule := Rule{
		ID:          id,
		Level:       5,
		Description: "Sample rule",
		Category:    "general",
		Groups:      []string{"general"},
		Enabled:     true,
	}

	c.JSON(http.StatusOK, rule)
}

func updateRule(c *gin.Context) {
	id := c.Param("id")

	var req struct {
		Enabled *bool `json:"enabled"`
		Level   int   `json:"level"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":      id,
		"message": "Rule updated",
	})
}

// Compliance handlers
func listComplianceReports(c *gin.Context) {
	reports := []ComplianceReport{
		{ID: "rpt-001", Framework: "PCI-DSS", Name: "PCI-DSS v4.0 Assessment", Score: 85.5, PassedCount: 171, FailedCount: 29, TotalChecks: 200, GeneratedAt: time.Now().Add(-24 * time.Hour), Status: "completed"},
		{ID: "rpt-002", Framework: "HIPAA", Name: "HIPAA Security Rule", Score: 92.0, PassedCount: 46, FailedCount: 4, TotalChecks: 50, GeneratedAt: time.Now().Add(-48 * time.Hour), Status: "completed"},
		{ID: "rpt-003", Framework: "CIS", Name: "CIS Benchmark Linux", Score: 78.0, PassedCount: 156, FailedCount: 44, TotalChecks: 200, GeneratedAt: time.Now().Add(-12 * time.Hour), Status: "completed"},
	}

	c.JSON(http.StatusOK, gin.H{"items": reports})
}

func generateComplianceReport(c *gin.Context) {
	var req struct {
		Framework string   `json:"framework" binding:"required"`
		AgentIDs  []string `json:"agent_ids"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	report := ComplianceReport{
		ID:          uuid.New().String(),
		Framework:   req.Framework,
		Name:        req.Framework + " Assessment",
		Status:      "running",
		GeneratedAt: time.Now(),
	}

	c.JSON(http.StatusAccepted, gin.H{
		"message": "Report generation started",
		"report":  report,
	})
}

func getComplianceReport(c *gin.Context) {
	id := c.Param("id")

	report := ComplianceReport{
		ID:          id,
		Framework:   "PCI-DSS",
		Name:        "PCI-DSS Assessment",
		Score:       85.5,
		PassedCount: 171,
		FailedCount: 29,
		TotalChecks: 200,
		GeneratedAt: time.Now(),
		Status:      "completed",
	}

	c.JSON(http.StatusOK, report)
}

func listFrameworks(c *gin.Context) {
	frameworks := []gin.H{
		{"id": "pci-dss", "name": "PCI-DSS v4.0", "description": "Payment Card Industry Data Security Standard"},
		{"id": "hipaa", "name": "HIPAA", "description": "Health Insurance Portability and Accountability Act"},
		{"id": "cis", "name": "CIS Benchmarks", "description": "Center for Internet Security Benchmarks"},
		{"id": "nist", "name": "NIST 800-53", "description": "NIST Security and Privacy Controls"},
		{"id": "gdpr", "name": "GDPR", "description": "General Data Protection Regulation"},
	}

	c.JSON(http.StatusOK, gin.H{"items": frameworks})
}

// Threat Intel handlers
func listThreatIntel(c *gin.Context) {
	threatStore.RLock()
	defer threatStore.RUnlock()

	threats := make([]*ThreatIntel, 0)
	for _, t := range threatStore.threats {
		threats = append(threats, t)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": threats,
		"total": len(threats),
	})
}

func addThreatIntel(c *gin.Context) {
	var req struct {
		Type        string `json:"type" binding:"required,oneof=ip domain hash url email"`
		Value       string `json:"value" binding:"required"`
		Confidence  int    `json:"confidence" binding:"min=0,max=100"`
		Severity    string `json:"severity" binding:"required,oneof=low medium high critical"`
		Source      string `json:"source"`
		Description string `json:"description"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	threat := &ThreatIntel{
		ID:          uuid.New().String(),
		Type:        req.Type,
		Value:       req.Value,
		Confidence:  req.Confidence,
		Severity:    req.Severity,
		Source:      req.Source,
		Description: req.Description,
		FirstSeen:   time.Now(),
		LastSeen:    time.Now(),
		Active:      true,
	}

	threatStore.Lock()
	threatStore.threats[threat.ID] = threat
	threatStore.Unlock()

	c.JSON(http.StatusCreated, threat)
}

func getThreatIntel(c *gin.Context) {
	id := c.Param("id")

	threatStore.RLock()
	threat, exists := threatStore.threats[id]
	threatStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Threat intel not found"})
		return
	}

	c.JSON(http.StatusOK, threat)
}

func deleteThreatIntel(c *gin.Context) {
	id := c.Param("id")

	threatStore.Lock()
	defer threatStore.Unlock()

	if _, exists := threatStore.threats[id]; !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Threat intel not found"})
		return
	}

	delete(threatStore.threats, id)
	c.Status(http.StatusNoContent)
}

func checkThreatIntel(c *gin.Context) {
	var req struct {
		Type  string `json:"type" binding:"required"`
		Value string `json:"value" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	threatStore.RLock()
	defer threatStore.RUnlock()

	for _, t := range threatStore.threats {
		if t.Type == req.Type && t.Value == req.Value && t.Active {
			c.JSON(http.StatusOK, gin.H{
				"found":  true,
				"threat": t,
			})
			return
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"found": false,
	})
}

// Incident Response handlers
func listIncidents(c *gin.Context) {
	incidentStore.RLock()
	defer incidentStore.RUnlock()

	status := c.Query("status")
	incidents := make([]*IncidentResponse, 0)

	for _, i := range incidentStore.incidents {
		if status != "" && i.Status != status {
			continue
		}
		incidents = append(incidents, i)
	}

	c.JSON(http.StatusOK, gin.H{
		"items": incidents,
		"total": len(incidents),
	})
}

func createIncident(c *gin.Context) {
	var req struct {
		Title      string `json:"title" binding:"required"`
		Severity   string `json:"severity" binding:"required,oneof=low medium high critical"`
		AlertID    string `json:"alert_id"`
		PlaybookID string `json:"playbook_id"`
		Assignee   string `json:"assignee"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	incident := &IncidentResponse{
		ID:         uuid.New().String(),
		Title:      req.Title,
		Severity:   req.Severity,
		AlertID:    req.AlertID,
		PlaybookID: req.PlaybookID,
		Assignee:   req.Assignee,
		Status:     "open",
		Actions:    []IRAction{},
		CreatedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}

	incidentStore.Lock()
	incidentStore.incidents[incident.ID] = incident
	incidentStore.Unlock()

	c.JSON(http.StatusCreated, incident)
}

func getIncident(c *gin.Context) {
	id := c.Param("id")

	incidentStore.RLock()
	incident, exists := incidentStore.incidents[id]
	incidentStore.RUnlock()

	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Incident not found"})
		return
	}

	c.JSON(http.StatusOK, incident)
}

func updateIncident(c *gin.Context) {
	id := c.Param("id")

	incidentStore.Lock()
	defer incidentStore.Unlock()

	incident, exists := incidentStore.incidents[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Incident not found"})
		return
	}

	var req struct {
		Status   string `json:"status"`
		Assignee string `json:"assignee"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if req.Status != "" {
		incident.Status = req.Status
	}
	if req.Assignee != "" {
		incident.Assignee = req.Assignee
	}
	incident.UpdatedAt = time.Now()

	c.JSON(http.StatusOK, incident)
}

func addIncidentAction(c *gin.Context) {
	id := c.Param("id")

	incidentStore.Lock()
	defer incidentStore.Unlock()

	incident, exists := incidentStore.incidents[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Incident not found"})
		return
	}

	var req struct {
		Type        string `json:"type" binding:"required"`
		Description string `json:"description" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	action := IRAction{
		ID:          uuid.New().String(),
		Type:        req.Type,
		Description: req.Description,
		Status:      "pending",
	}

	incident.Actions = append(incident.Actions, action)
	incident.UpdatedAt = time.Now()

	c.JSON(http.StatusCreated, action)
}

func closeIncident(c *gin.Context) {
	id := c.Param("id")

	incidentStore.Lock()
	defer incidentStore.Unlock()

	incident, exists := incidentStore.incidents[id]
	if !exists {
		c.JSON(http.StatusNotFound, gin.H{"error": "Incident not found"})
		return
	}

	now := time.Now()
	incident.Status = "closed"
	incident.ClosedAt = &now
	incident.UpdatedAt = now

	c.JSON(http.StatusOK, incident)
}

// FIM handlers
func listFIMEvents(c *gin.Context) {
	events := []gin.H{
		{"id": "fim-001", "timestamp": time.Now().Add(-1 * time.Hour), "file": "/etc/passwd", "action": "modified", "agent_id": "001"},
		{"id": "fim-002", "timestamp": time.Now().Add(-2 * time.Hour), "file": "/etc/shadow", "action": "accessed", "agent_id": "001"},
		{"id": "fim-003", "timestamp": time.Now().Add(-30 * time.Minute), "file": "/var/log/auth.log", "action": "modified", "agent_id": "002"},
	}

	c.JSON(http.StatusOK, gin.H{"items": events})
}

func listMonitoredFiles(c *gin.Context) {
	files := []gin.H{
		{"path": "/etc/passwd", "check_type": "checksum", "last_check": time.Now()},
		{"path": "/etc/shadow", "check_type": "checksum", "last_check": time.Now()},
		{"path": "/etc/sudoers", "check_type": "checksum", "last_check": time.Now()},
		{"path": "/var/log/", "check_type": "realtime", "last_check": time.Now()},
	}

	c.JSON(http.StatusOK, gin.H{"items": files})
}

// Helper functions
func generateMockEvents() {
	categories := []string{"authentication", "file_integrity", "network", "system", "malware"}
	sources := []string{"syslog", "auth.log", "audit", "fim", "rootcheck"}

	for i := 0; i < 50; i++ {
		event := &SecurityEvent{
			ID:        uuid.New().String(),
			Timestamp: time.Now().Add(-time.Duration(i) * 10 * time.Minute),
			AgentID:   "001",
			AgentName: "cvp-host-01",
			RuleID:    "100001",
			RuleLevel: (i % 15) + 1,
			RuleDesc:  "Sample security event",
			Category:  categories[i%len(categories)],
			Source:    sources[i%len(sources)],
		}

		eventStore.events = append(eventStore.events, event)

		// Create alert for high-level events
		if event.RuleLevel >= 10 {
			alert := &Alert{
				ID:          uuid.New().String(),
				Timestamp:   event.Timestamp,
				Severity:    getSeverityFromLevel(event.RuleLevel),
				Title:       event.RuleDesc,
				Description: "Automated alert from security event",
				Source:      event.Source,
				AgentID:     event.AgentID,
				RuleID:      event.RuleID,
				Status:      "open",
			}
			alertStore.alerts[alert.ID] = alert
		}
	}
}

func generatePeriodicEvents() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		event := &SecurityEvent{
			ID:        uuid.New().String(),
			Timestamp: time.Now(),
			AgentID:   "001",
			AgentName: "cvp-host-01",
			RuleID:    "100001",
			RuleLevel: 3,
			RuleDesc:  "Periodic health check",
			Category:  "system",
			Source:    "healthcheck",
		}

		eventStore.Lock()
		eventStore.events = append(eventStore.events, event)
		// Keep only last 1000 events
		if len(eventStore.events) > 1000 {
			eventStore.events = eventStore.events[len(eventStore.events)-1000:]
		}
		eventStore.Unlock()
	}
}

func getSeverityFromLevel(level int) string {
	switch {
	case level >= 12:
		return "critical"
	case level >= 8:
		return "high"
	case level >= 4:
		return "medium"
	default:
		return "low"
	}
}

// JSON helper
func toJSON(v interface{}) string {
	b, _ := json.Marshal(v)
	return string(b)
}
