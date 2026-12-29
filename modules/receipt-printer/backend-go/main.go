package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	port, token := os.Getenv("TOOLNEST_PLUGIN_PORT"), os.Getenv("TOOLNEST_PLUGIN_TOKEN")
	if port == "" || token == "" {
		log.Fatal("missing ToolNest runtime configuration")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	mux := http.NewServeMux()
	registerReceipts(mux, token, os.Getenv("TOOLNEST_PLUGIN_DATA_DIR"))
	mux.HandleFunc("POST /notifications/test", notificationTest(os.Getenv("TOOLNEST_PLUGIN_PLATFORM_API_URL"), token))
	reply := func(w http.ResponseWriter, data map[string]any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(data)
	}
	mux.HandleFunc("GET /health/ready", func(w http.ResponseWriter, _ *http.Request) {
		reply(w, map[string]any{"ready": true, "module_id": os.Getenv("TOOLNEST_PLUGIN_ID"), "release_id": os.Getenv("TOOLNEST_PLUGIN_RELEASE_ID")})
	})
	mux.HandleFunc("POST /health/shutdown", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
		stop()
	})
	server := &http.Server{Addr: net.JoinHostPort("127.0.0.1", port), ReadHeaderTimeout: 5 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Toolnest-Internal-Token")), []byte(token)) != 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			mux.ServeHTTP(w, r)
		})}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-ctx.Done():
		deadline, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := server.Shutdown(deadline); err != nil {
			log.Fatal(err)
		}
	}
}
