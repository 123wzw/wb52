package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"github.com/crawler/master/internal/alerter"
	"github.com/crawler/master/internal/cache"
	"github.com/crawler/master/internal/config"
	"github.com/crawler/master/internal/grpcserver"
	"github.com/crawler/master/internal/heartbeat"
	"github.com/crawler/master/internal/httpserver"
	"github.com/crawler/master/internal/models"
	"github.com/crawler/master/internal/scheduler"
)

func main() {
	configPath := flag.String("config", "config.yaml", "path to config file")
	flag.Parse()

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	db, err := gorm.Open(mysql.Open(cfg.Database.DSN()), &gorm.Config{})
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}

	sqlDB, err := db.DB()
	if err != nil {
		log.Fatalf("get sql db: %v", err)
	}
	defer sqlDB.Close()

	if err := db.AutoMigrate(&models.Task{}, &models.TaskResult{}, &models.Node{}, &models.NodeCommand{}, &models.Alert{}); err != nil {
		log.Fatalf("migrate database: %v", err)
	}

	cache, err := cache.New(cfg)
	if err != nil {
		log.Fatalf("connect redis: %v", err)
	}
	defer cache.Close()

	alertMgr := alerter.New(cfg, db, cache)

	scheduler := scheduler.New(cfg, db, cache, alertMgr)
	scheduler.Start()
	defer scheduler.Stop()

	heartbeatMgr := heartbeat.NewManager(cfg, db, cache)
	heartbeatMgr.Start()

	grpcServer := grpcserver.New(cfg, scheduler, heartbeatMgr)
	if err := grpcServer.Start(); err != nil {
		log.Fatalf("start grpc server: %v", err)
	}
	defer grpcServer.Stop()

	httpServer := httpserver.New(cfg, db, cache, scheduler, heartbeatMgr, grpcServer, alertMgr)
	if err := httpServer.Start(); err != nil {
		log.Fatalf("start http server: %v", err)
	}
	defer httpServer.Stop()

	fmt.Println("Crawler Master started successfully")
	fmt.Printf("gRPC server: :%d\n", cfg.Server.GRPCPort)
	fmt.Printf("HTTP server: :%d\n", cfg.Server.HTTPPort)

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("\nShutting down...")
}
