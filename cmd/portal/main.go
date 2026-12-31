// Command portal serves the separate, text-only visitor origin.
// It needs a website channel configuration, not an agent API token.
package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Tencent/WeKnora/internal/portal"
)

func main() {
	var c struct {
		WebsiteToken string `json:"website_token"`
		Title        string `json:"title"`
		SessionKey   string `json:"session_key"`
		Upstream     string `json:"upstream"`
		Origin       string `json:"origin"`
		Listen       string `json:"listen"`
	}
	raw, err := os.ReadFile(os.Getenv("ISLE_PORTAL_CONFIG"))
	if err != nil || json.Unmarshal(raw, &c) != nil || c.Title == "" || c.Listen == "" {
		log.Fatal("missing or invalid portal config")
	}
	key, err := hex.DecodeString(c.SessionKey)
	if err != nil {
		log.Fatal("invalid session key")
	}
	h, err := portal.New(portal.Options{Origin: c.Origin, Upstream: c.Upstream, WebsiteToken: c.WebsiteToken, Title: c.Title, Key: key})
	if err != nil {
		log.Fatal(err)
	}
	web := &http.Server{Addr: c.Listen, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 12 * time.Second, WriteTimeout: 18 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	go func() {
		<-ctx.Done()
		timeout, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = web.Shutdown(timeout)
		close(done)
	}()
	if err = web.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
	<-done
}
