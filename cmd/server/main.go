package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"time"

	"example.com/hwj-go-0224/internal/claims"
)

func main() {
	address := os.Getenv("LISTEN_ADDR")
	if address == "" {
		address = ":8080"
	}
	server := &http.Server{Addr: address, Handler: claims.NewHandler(claims.NewService(time.Now)), ReadHeaderTimeout: 5 * time.Second}
	log.Printf("保险理赔服务监听 %s", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
