package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/tlud/fossboooks/backend/internal/config"
	"github.com/tlud/fossboooks/backend/internal/db"
	"github.com/tlud/fossboooks/backend/internal/router"
	"github.com/tlud/fossboooks/backend/migrations"
)

func main() {
	cfg := config.Load()
	pool, err := db.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db connect: %v", err)
	}
	defer pool.Close()

	migrationCtx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := migrations.Apply(migrationCtx, pool); err != nil {
		log.Fatalf("migrations: %v", err)
	}

	r := router.New(cfg, pool)
	log.Printf("backend listening on :%s", cfg.AppPort)
	if err := http.ListenAndServe(":"+cfg.AppPort, r); err != nil {
		log.Fatalf("server: %v", err)
	}
}
