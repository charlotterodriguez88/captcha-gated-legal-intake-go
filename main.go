package main

import (
	"log"
	"net/http"
	"os"
)

func main() {
	baseURL := os.Getenv("INFRAI_BASE_URL")
	if baseURL == "" {
		baseURL = "https://api.infrai.cc"
	}
	client, err := NewInfraiClient(baseURL)
	if err != nil {
		log.Fatal(err)
	}
	log.Println("legal intake listening on :8080")
	log.Fatal(http.ListenAndServe(":8080", IntakeService{client: client}))
}
