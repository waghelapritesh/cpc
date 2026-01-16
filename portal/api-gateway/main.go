// CPC API Gateway
// Routes requests to appropriate microservices
package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

// Service configuration
type ServiceConfig struct {
	Name    string
	URL     string
	Prefix  string
	Healthy bool
}

// Gateway configuration
type GatewayConfig struct {
	Port       string
	JWTSecret  string
	Services   map[string]*ServiceConfig
	RateLimit  int
	CORSOrigin string
}

var config = &GatewayConfig{
	Port:       getEnv("CPC_GATEWAY_PORT", "8080"),
	JWTSecret:  getEnv("CPC_JWT_SECRET", "cpc-secret-change-me"),
	RateLimit:  100,
	CORSOrigin: getEnv("CPC_CORS_ORIGIN", "*"),
	Services: map[string]*ServiceConfig{
		"cloud": {
			Name:    "private-cloud",
			URL:     getEnv("CPC_CLOUD_URL", "http://private-cloud:8081"),
			Prefix:  "/api/v1/cloud",
			Healthy: true,
		},
		"gateway": {
			Name:    "public-gateway",
			URL:     getEnv("CPC_GATEWAY_URL", "http://public-gateway:8082"),
			Prefix:  "/api/v1/gateway",
			Healthy: true,
		},
		"replication": {
			Name:    "replication",
			URL:     getEnv("CPC_REPLICATION_URL", "http://replication:8083"),
			Prefix:  "/api/v1/replication",
			Healthy: true,
		},
		"orchestration": {
			Name:    "orchestration",
			URL:     getEnv("CPC_ORCHESTRATION_URL", "http://orchestration:8084"),
			Prefix:  "/api/v1/orchestration",
			Healthy: true,
		},
		"monitoring": {
			Name:    "monitoring",
			URL:     getEnv("CPC_MONITORING_URL", "http://monitoring:8085"),
			Prefix:  "/api/v1/monitoring",
			Healthy: true,
		},
		"alerting": {
			Name:    "alerting",
			URL:     getEnv("CPC_ALERTING_URL", "http://alerting:8086"),
			Prefix:  "/api/v1/alerting",
			Healthy: true,
		},
		"siem": {
			Name:    "siem",
			URL:     getEnv("CPC_SIEM_URL", "http://siem:8087"),
			Prefix:  "/api/v1/siem",
			Healthy: true,
		},
		"vapt": {
			Name:    "vapt",
			URL:     getEnv("CPC_VAPT_URL", "http://vapt:8088"),
			Prefix:  "/api/v1/vapt",
			Healthy: true,
		},
		"storage": {
			Name:    "storage",
			URL:     getEnv("CPC_STORAGE_URL", "http://storage:8089"),
			Prefix:  "/api/v1/storage",
			Healthy: true,
		},
		"network": {
			Name:    "network",
			URL:     getEnv("CPC_NETWORK_URL", "http://network:8090"),
			Prefix:  "/api/v1/network",
			Healthy: true,
		},
	},
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// JWT Claims
type Claims struct {
	Username string   `json:"username"`
	Roles    []string `json:"roles"`
	jwt.RegisteredClaims
}

func main() {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()

	// Middleware
	r.Use(gin.Recovery())
	r.Use(loggerMiddleware())
	r.Use(corsMiddleware())

	// Health endpoints
	r.GET("/health", healthHandler)
	r.GET("/health/services", servicesHealthHandler)

	// Auth endpoints (no auth required)
	r.POST("/api/v1/auth/login", loginHandler)
	r.POST("/api/v1/auth/refresh", refreshHandler)

	// API routes (auth required)
	api := r.Group("/api/v1")
	api.Use(authMiddleware())
	{
		// Route to services
		for _, svc := range config.Services {
			setupServiceProxy(api, svc)
		}
	}

	// Start server
	srv := &http.Server{
		Addr:         ":" + config.Port,
		Handler:      r,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		log.Printf("CPC API Gateway starting on port %s", config.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down API Gateway...")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("Server shutdown error: %v", err)
	}
	log.Println("API Gateway stopped")
}

// Setup proxy for a service
func setupServiceProxy(group *gin.RouterGroup, svc *ServiceConfig) {
	target, err := url.Parse(svc.URL)
	if err != nil {
		log.Printf("Invalid URL for service %s: %v", svc.Name, err)
		return
	}

	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Printf("Proxy error for %s: %v", svc.Name, err)
		w.WriteHeader(http.StatusBadGateway)
		fmt.Fprintf(w, `{"error":"Service unavailable: %s"}`, svc.Name)
	}

	// Strip prefix before forwarding
	prefix := strings.TrimPrefix(svc.Prefix, "/api/v1")
	group.Any(prefix+"/*path", func(c *gin.Context) {
		if !svc.Healthy {
			c.JSON(http.StatusServiceUnavailable, gin.H{
				"error": fmt.Sprintf("Service %s is unhealthy", svc.Name),
			})
			return
		}

		// Modify request path
		c.Request.URL.Path = strings.TrimPrefix(c.Request.URL.Path, svc.Prefix)
		if c.Request.URL.Path == "" {
			c.Request.URL.Path = "/"
		}

		proxy.ServeHTTP(c.Writer, c.Request)
	})
}

// Middleware
func loggerMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		log.Printf("%s %s %d %v", c.Request.Method, path, status, latency)
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", config.CORSOrigin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization")
		c.Header("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

func authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Missing authorization header"})
			return
		}

		tokenString := strings.TrimPrefix(authHeader, "Bearer ")
		if tokenString == authHeader {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid authorization format"})
			return
		}

		token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
			if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, fmt.Errorf("unexpected signing method")
			}
			return []byte(config.JWTSecret), nil
		})

		if err != nil || !token.Valid {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid token"})
			return
		}

		claims, ok := token.Claims.(*Claims)
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid claims"})
			return
		}

		c.Set("username", claims.Username)
		c.Set("roles", claims.Roles)
		c.Next()
	}
}

// Handlers
func healthHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":    "healthy",
		"service":   "cpc-api-gateway",
		"timestamp": time.Now().UTC(),
	})
}

func servicesHealthHandler(c *gin.Context) {
	services := make(map[string]gin.H)
	for name, svc := range config.Services {
		status := "healthy"
		if !svc.Healthy {
			status = "unhealthy"
		}
		services[name] = gin.H{
			"name":   svc.Name,
			"url":    svc.URL,
			"status": status,
		}
	}
	c.JSON(http.StatusOK, gin.H{"services": services})
}

func loginHandler(c *gin.Context) {
	var req struct {
		Username string `json:"username" binding:"required"`
		Password string `json:"password" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	// TODO: Validate against user database
	// For now, accept admin/admin
	if req.Username != "admin" || req.Password != "admin" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid credentials"})
		return
	}

	accessToken, err := generateToken(req.Username, []string{"admin"}, 24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	refreshToken, err := generateToken(req.Username, []string{"admin"}, 7*24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate refresh token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"expires_in":    86400,
		"token_type":    "Bearer",
	})
}

func refreshHandler(c *gin.Context) {
	var req struct {
		RefreshToken string `json:"refresh_token" binding:"required"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	token, err := jwt.ParseWithClaims(req.RefreshToken, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		return []byte(config.JWTSecret), nil
	})

	if err != nil || !token.Valid {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid refresh token"})
		return
	}

	claims, ok := token.Claims.(*Claims)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Invalid claims"})
		return
	}

	accessToken, err := generateToken(claims.Username, claims.Roles, 24*time.Hour)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate token"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"access_token": accessToken,
		"expires_in":   86400,
		"token_type":   "Bearer",
	})
}

func generateToken(username string, roles []string, expiry time.Duration) (string, error) {
	claims := &Claims{
		Username: username,
		Roles:    roles,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(expiry)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "cpc-gateway",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(config.JWTSecret))
}
