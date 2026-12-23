package workflow

import (
	"context"
	"encoding/base64"
	"testing"
)

type recordingStore struct {
	format string
	key    string
	data   []byte
}

func (s *recordingStore) Convert(_ context.Context, _ []byte, _ string, format string) (ConvertedImage, error) {
	s.format = format
	return ConvertedImage{DataBase64: base64.StdEncoding.EncodeToString([]byte("converted")), ContentType: "image/" + format}, nil
}

func (s *recordingStore) PutObject(_ context.Context, _, key string, data []byte) error {
	s.key = key
	s.data = data
	return nil
}

func TestProcessSelectsFormatAndEmitsPatientSafeNotification(t *testing.T) {
	tests := []struct {
		name        string
		format      string
		wantKey     string
		wantContent string
	}{
		{name: "webp", format: "webp", wantKey: "appointments/appt-42/clinical-upload.webp", wantContent: "image/webp"},
		{name: "avif case normalized", format: "AVIF", wantKey: "appointments/appt-42/clinical-upload.avif", wantContent: "image/avif"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := &recordingStore{}
			processor := NewProcessor(store, "clinical-images")
			notice, err := processor.Process(context.Background(), AppointmentUpload{
				AppointmentID: "appt-42", PatientReference: "patient-private-7",
				Filename: "scan.png", Image: []byte("source"), Format: tc.format,
			})
			if err != nil {
				t.Fatal(err)
			}
			if store.format != stringsLower(tc.format) || store.key != tc.wantKey || string(store.data) != "converted" {
				t.Fatalf("conversion/store boundary = format %q, key %q, data %q", store.format, store.key, store.data)
			}
			if notice.State != "image_ready" || notice.ObjectKey != tc.wantKey || notice.ContentType != tc.wantContent {
				t.Fatalf("notification = %+v", notice)
			}
			if notice.AppointmentID == "patient-private-7" {
				t.Fatal("notification exposed patient reference")
			}
		})
	}
}

func stringsLower(value string) string {
	if value == "AVIF" {
		return "avif"
	}
	return value
}
