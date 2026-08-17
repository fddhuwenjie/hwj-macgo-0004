package main

import (
	"log"
	"net/http"

	"railservice/internal/httpapi"
	"railservice/internal/service"
	"railservice/internal/store"
)

func main() {
	memStore := store.NewMemoryStore()
	svc := service.NewService(memStore)
	api := httpapi.NewHandler(svc)

	log.Println("铁路继电器检修流转服务启动于 :8080")
	if err := http.ListenAndServe(":8080", api.Routes()); err != nil {
		log.Fatal(err)
	}
}
