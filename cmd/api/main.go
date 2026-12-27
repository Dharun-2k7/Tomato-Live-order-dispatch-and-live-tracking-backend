package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/database"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/httpapi"
	"github.com/gin-gonic/gin"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := database.Open(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	gin.SetMode(gin.ReleaseMode)
	router := httpapi.Router(db.Ready)
	httpapi.Frontend(router, "frontend/dist")
	services, err := httpapi.Mount(router, db.Pool(), cfg)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              fmt.Sprintf("0.0.0.0:%d", cfg.Port),
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	backgroundDone := make(chan struct{})
	go func() {
		defer close(backgroundDone)
		db.Initialize(ctx, func() error { return services.Dispatch.Client.Start(context.Background()) })
		if ctx.Err() == nil {
			services.Tracking.Run(ctx)
		}
	}()
	defer func() {
		stop()
		<-backgroundDone
		drain, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := services.Dispatch.Client.Stop(drain); err != nil {
			log.Print("worker drain timed out, cancelling active jobs")
			services.Dispatch.Client.StopAndCancel(context.Background())
		}
	}()
	result := make(chan error, 1)
	go func() {
		log.Printf("starting HTTP on %s", server.Addr)
		result <- server.ListenAndServe()
	}()
	select {
	case err := <-result:
		stop()
		return err
	case <-ctx.Done():
		log.Print("shutting down HTTP")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			return err
		}
		err := <-result
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}
