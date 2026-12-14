package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
)

type systemUsage struct {
	CPU float64 `json:"cpu"`
}

func getEnv(key, fallback string) string {
	value := os.Getenv(key)

	if len(value) == 0 {
		return fallback
	} else {
		return value
	}
}

func handleSystem(w http.ResponseWriter, r *http.Request) {
	cpu := systemUsage{CPU: 45}
	
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(cpu)
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/system", handleSystem)

	port := getEnv("PORT", "8082")
	log.Println("listening on :" + port)
	log.Fatal(http.ListenAndServe(":"+port, mux))
}
