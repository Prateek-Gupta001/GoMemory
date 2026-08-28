package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Prateek-Gupta001/GoMemory/api"
	"github.com/Prateek-Gupta001/GoMemory/embed"
	"github.com/Prateek-Gupta001/GoMemory/llm"
	logger "github.com/Prateek-Gupta001/GoMemory/log"
	"github.com/Prateek-Gupta001/GoMemory/memory"
	"github.com/Prateek-Gupta001/GoMemory/redis"
	"github.com/Prateek-Gupta001/GoMemory/vectordb"
	"github.com/joho/godotenv"
	"github.com/nats-io/nats.go"
)

func PrintBanner() {
	// ANSI Color Codes for that "Futuristic Terminal" look
	const (
		Reset   = "\033[0m"
		Cyan    = "\033[36m"
		Green   = "\033[32m"
		Magenta = "\033[35m"
		Bold    = "\033[1m"
	)

	banner := `
   ______      __  ___                          
  / ____/___  /  |/  /___  ____ ___  ____  _____ __  __
 / / __/ __ \/ /|_/ / __ \/ __ ` + "`" + `__ \/ __ \/ ___/ / / /
/ /_/ / /_/ / /  / /  __/ / / / / / /_/ / /   / /_/ / 
\____/\____/_/  /_/\___/_/ /_/ /_/\____/_/    \__, /  
                                             /____/   
`
	fmt.Println(Cyan + Bold + banner + Reset)
	fmt.Printf("%s:: GoMemory Cortex v1.0 ::%s %sThe future of memory for AI Agents is here%s\n\n", Magenta, Reset, Bold, Reset)

	// The "System Check" sequence
	fmt.Println(Green + " ✓ " + Reset + "Gatekeeper Protocol........ " + Green + "ONLINE" + Reset)
	fmt.Println(Green + " ✓ " + Reset + "Predatory Pruning.......... " + Green + "ACTIVE" + Reset)
	fmt.Println(Green + " ✓ " + Reset + "Vector Uplink.............. " + Green + "ESTABLISHED" + Reset)
	fmt.Println(Green + " ✓ " + Reset + "Recall Systems............. " + Green + "READY" + Reset)
	fmt.Println("") // Spacer
}

func main() {
	PrintBanner()
	logger.SetLogger()
	err := godotenv.Load()
	if err != nil {
		slog.Error("got this error while trying to load a dotenv file", "error", err)
	}

	vectordb, err := vectordb.NewQdrantMemoryDB()
	if err != nil {
		slog.Error("Got this error while trying to intialise the vector db", "err", err)

	}
	llm, err := llm.NewGeminiLLM()
	if err != nil {
		slog.Error("Got this error while trying to generate a new geminiLLM client", "error", err)
		os.Exit(1)
	}
	embeddingURL := os.Getenv("EMBEDDING_SERVICE_URL")
	if embeddingURL == "" {
		embeddingURL = "localhost:50051"
	}
	var embedClient *embed.EmbeddingClient // NOTE: Adjust pointer type if your package exports it differently
	var embedErr error

	// The embedding service takes ~90 seconds to download ONNX weights on first boot.
	// Retrying up to 36 times with a 5-second interval (3 minutes total).
	for i := 0; i < 36; i++ {
		embedClient, embedErr = embed.NewEmbeddingClient(embeddingURL)
		if embedErr == nil {
			slog.Info("Successfully connected to the Embedding Microservice.")
			break
		}
		slog.Warn("Embedding service not ready (likely downloading weights), retrying in 5 seconds...", "attempt", i+1)
		time.Sleep(5 * time.Second)
	}

	if embedErr != nil {
		slog.Error("Failed to connect to Embedding Microservice after 3 minutes", "error", embedErr)
		panic(embedErr)
	}
	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		natsURL = nats.DefaultURL // falls back to nats://127.0.0.1:4222 natively
	}
	nc, err := nats.Connect(natsURL)
	if err != nil {
		slog.Error("can't connect to NATS", "error", err)
		panic(err)
	}

	js, err := nc.JetStream()
	if err != nil {
		panic(err)
	}
	saveToFile := os.Getenv("JETSTREAM_SAVE_TO_FILE")
	if saveToFile == "true" {
		// Enable JetStream file saving logic
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     "MEMORY_SYSTEM",
			Subjects: []string{"memory_work"},
			Storage:  nats.FileStorage, //For production This will make our stuff persist in file and
		}) //and allow us to not lose our memory jobs in case of a server outage.
	} else {
		_, err = js.AddStream(&nats.StreamConfig{
			Name:     "MEMORY_SYSTEM",
			Subjects: []string{"memory_work"},
		})
	}
	if err != nil {
		panic(err)
	}

	// shutdown, err := telemetry.InitTracer("Go_Memory")
	// if err != nil {
	// 	slog.Error("failed to init tracer", "error", err)
	// 	os.Exit(1)
	// }
	// defer func() {
	// 	if err := shutdown(context.Background()); err != nil {
	// 		slog.Error("failed to shutdown tracer", "error", err)
	// 	}
	// }()
	defer nc.Close()
	RC := redis.NewRedisOperationalStore()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	memory, err := memory.NewMemoryAgent(vectordb, llm, embedClient, js, RC, 5000, 2, ctx)
	if err != nil {
		slog.Error("Got this error while trying to intialise the new Qdrant Memory DB", "error", err)
	}
	server := api.NewMemoryServer(":9000", memory)
	if err := server.Run(ctx, stop); err != nil {
		slog.Error("Got this error while running the server!", "error", err)
		panic(err)
	}
}
