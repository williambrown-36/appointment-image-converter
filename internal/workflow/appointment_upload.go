package workflow

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
)

type ImageStore interface {
	Convert(ctx context.Context, image []byte, filename, format string) (ConvertedImage, error)
	PutObject(ctx context.Context, bucket, key string, data []byte) error
}

type ConvertedImage struct {
	DataBase64  string
	ContentType string
}

type AppointmentUpload struct {
	AppointmentID    string
	PatientReference string
	Filename         string
	Image            []byte
	Format           string
}

type OperationalNotification struct {
	AppointmentID string `json:"appointment_id"`
	State         string `json:"state"`
	ObjectKey     string `json:"object_key"`
	ContentType   string `json:"content_type"`
}

type Processor struct {
	store  ImageStore
	bucket string
}

func NewProcessor(store ImageStore, bucket string) *Processor {
	return &Processor{store: store, bucket: bucket}
}

func (p *Processor) Process(ctx context.Context, upload AppointmentUpload) (OperationalNotification, error) {
	if upload.AppointmentID == "" || upload.PatientReference == "" || len(upload.Image) == 0 {
		return OperationalNotification{}, errors.New("appointment_id, patient_reference, and image are required")
	}
	format := strings.ToLower(upload.Format)
	if format != "webp" && format != "avif" {
		return OperationalNotification{}, errors.New("format must be webp or avif")
	}

	converted, err := p.store.Convert(ctx, upload.Image, upload.Filename, format)
	if err != nil {
		return OperationalNotification{}, fmt.Errorf("convert appointment image: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(converted.DataBase64)
	if err != nil {
		return OperationalNotification{}, fmt.Errorf("decode converted image: %w", err)
	}
	key := "appointments/" + upload.AppointmentID + "/clinical-upload." + format
	if err := p.store.PutObject(ctx, p.bucket, key, data); err != nil {
		return OperationalNotification{}, fmt.Errorf("store appointment image: %w", err)
	}

	return OperationalNotification{
		AppointmentID: upload.AppointmentID,
		State:         "image_ready",
		ObjectKey:     key,
		ContentType:   converted.ContentType,
	}, nil
}
