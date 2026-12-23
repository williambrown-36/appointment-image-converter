package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"example.com/appointment-image-service/internal/infrai"
	"example.com/appointment-image-service/internal/workflow"
)

const bucketName = "appointment-images"

type imageStoreAdapter struct {
	client *infrai.Client
	mu     sync.Mutex
	keys   map[string]bool
}

func (a *imageStoreAdapter) Convert(ctx context.Context, image []byte, filename, format string) (workflow.ConvertedImage, error) {
	result, err := a.client.Convert(ctx, image, filename, format)
	return workflow.ConvertedImage{DataBase64: result.DataBase64, ContentType: result.ContentType}, err
}

func (a *imageStoreAdapter) PutObject(ctx context.Context, bucket, key string, data []byte) error {
	a.mu.Lock()
	a.keys[key] = true
	a.mu.Unlock()
	return a.client.PutObject(ctx, bucket, key, data)
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	key := os.Getenv("INFRAI_API_KEY")
	baseURL := os.Getenv("INFRAI_BASE_URL")
	if baseURL == "" {
		baseURL = infrai.DefaultBaseURL
	}
	client, err := infrai.New(baseURL, key, nil)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := client.CreateBucket(ctx, bucketName); err != nil {
		return fmt.Errorf("initialize storage: %w", err)
	}

	adapter := &imageStoreAdapter{client: client, keys: make(map[string]bool)}
	defer func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cleanupCancel()
		for key := range adapter.keys {
			if err := client.DeleteObject(cleanupCtx, bucketName, key); err != nil {
				log.Printf("delete object %s: %v", key, err)
			}
		}
		if err := client.DeleteBucket(cleanupCtx, bucketName); err != nil {
			log.Printf("delete bucket %s: %v", bucketName, err)
		}
	}()
	processor := workflow.NewProcessor(adapter, bucketName)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /appointments/{appointmentID}/images", uploadHandler(processor))
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	server := &http.Server{Addr: ":8080", Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("health image service listening on %s", server.Addr)
	stopCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan struct{})
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		select {
		case <-stopCtx.Done():
			shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer shutdownCancel()
			if err := server.Shutdown(shutdownCtx); err != nil {
				log.Printf("shutdown: %v", err)
			}
		case <-done:
		}
	}()
	err = server.ListenAndServe()
	close(done)
	<-shutdownDone
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func uploadHandler(processor *workflow.Processor) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(20 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid multipart request"})
			return
		}
		file, header, err := r.FormFile("image")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "image is required"})
			return
		}
		defer file.Close()
		image, err := io.ReadAll(io.LimitReader(file, 20<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "cannot read image"})
			return
		}

		notice, err := processor.Process(r.Context(), workflow.AppointmentUpload{
			AppointmentID:    r.PathValue("appointmentID"),
			PatientReference: r.FormValue("patient_reference"),
			Filename:         header.Filename,
			Image:            image,
			Format:           r.FormValue("format"),
		})
		if err != nil {
			status := http.StatusBadGateway
			var apiErr *infrai.APIError
			if errors.As(err, &apiErr) && apiErr.HTTPStatus >= 400 && apiErr.HTTPStatus < 500 {
				status = apiErr.HTTPStatus
			} else if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "format must") {
				status = http.StatusBadRequest
			}
			writeJSON(w, status, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusCreated, notice)
	}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
}
