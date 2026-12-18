package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"livepoll-backend/internal/config"
	"livepoll-backend/internal/handlers"
	"livepoll-backend/internal/middleware"
	"livepoll-backend/internal/realtime"
	"livepoll-backend/internal/store"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("configuration error: %v", err)
	}
	gin.SetMode(cfg.GinMode)

	rootCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	mongoStore, err := store.NewMongoStore(rootCtx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		log.Fatalf("mongodb connection failed: %v", err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mongoStore.Close(shutdownCtx)
	}()

	redisStore, err := store.NewRedisStore(rootCtx, cfg.RedisURL)
	if err != nil {
		log.Fatalf("redis connection failed: %v", err)
	}
	defer func() {
		_ = redisStore.Close()
	}()

	persister := store.NewVotePersister(mongoStore, 4, 1024)
	defer persister.Close()

	hub := realtime.NewHub(redisStore)
	go hub.Run(rootCtx)

	healthHandler := handlers.NewHealthHandler(mongoStore, redisStore)
	authHandler := handlers.NewAuthHandler(mongoStore, cfg)
	pollHandler := handlers.NewPollHandler(mongoStore, redisStore, hub)
	votingHandler := handlers.NewVotingHandler(mongoStore, redisStore, persister, hub, cfg)

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.Use(middleware.CORS(cfg.CORSOrigins))

	api := router.Group("/api")
	{
		api.GET("/health", healthHandler.Check)

		authGroup := api.Group("/auth")
		authGroup.Use(middleware.RateLimit(redisStore.Client(), "auth", 30, time.Minute))
		{
			authGroup.POST("/register", authHandler.Register)
			authGroup.POST("/login", authHandler.Login)
			authGroup.POST("/logout", authHandler.Logout)
			authGroup.GET("/me", middleware.RequireAuth(cfg.JWTSecret), authHandler.Me)
		}

		// Protected creator endpoints
		api.GET("/my-polls", middleware.RequireAuth(cfg.JWTSecret), pollHandler.ListMyPolls)

		pollsGroup := api.Group("/polls")
		{
			pollsGroup.POST("", middleware.RequireAuth(cfg.JWTSecret), middleware.RateLimit(redisStore.Client(), "create", 20, time.Minute), pollHandler.CreatePoll)
			pollsGroup.PATCH("/:code/controls", middleware.RequireAuth(cfg.JWTSecret), pollHandler.UpdateControls)
			pollsGroup.DELETE("/:code", middleware.RequireAuth(cfg.JWTSecret), pollHandler.DeletePoll)

			// Public audience & real-time endpoints (OptionalAuth lets creators view blind counts live)
			pollsGroup.GET("/:code", middleware.OptionalAuth(cfg.JWTSecret), votingHandler.GetPoll)
			pollsGroup.POST("/:code/vote", middleware.OptionalAuth(cfg.JWTSecret), middleware.RateLimit(redisStore.Client(), "vote", 40, time.Minute), votingHandler.CastVote)
			pollsGroup.GET("/:code/events", middleware.OptionalAuth(cfg.JWTSecret), votingHandler.StreamEvents)
		}
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("LivePoll Go server listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server listen failed: %v", err)
		}
	}()

	<-rootCtx.Done()
	log.Println("Shutting down gracefully...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("server shutdown error: %v", err)
	}
}
