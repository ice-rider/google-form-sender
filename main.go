package main

import (
	"embed"
	"flag"
	"io/fs"
	"log"
	"net/http"

	"github.com/parser-app/cmd/server"
)

//go:embed web/static/*
var staticFS embed.FS

func main() {
	port := flag.String("port", ":1488", "Порт для сервера")
	flag.Parse()

	// Создаем FS из встроенной статики
	webFS, err := fs.Sub(staticFS, "web/static")
	if err != nil {
		log.Fatalf("Ошибка доступа к статике: %v", err)
	}
	staticHandler := http.FileServer(http.FS(webFS))

	// Запуск сервера с встроенной статикой
	log.Fatal(server.Run(*port, staticHandler))
}
