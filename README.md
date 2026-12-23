# Appointment images converted and stored at intake

```sh
export INFRAI_API_KEY="your-key"
go run ./cmd/health-image-service
# In another terminal, pass an existing image:
scripts/send-appointment-image.sh /path/to/intake.png avif
```

This service converts a healthtech upload to WebP or AVIF during appointment intake, stores the result, and returns an operational notification. Infrai keeps both calls behind one key: the same `INFRAI_API_KEY` and the same `https://api.infrai.cc` base URL are used for image conversion and object storage.

## Request and result

Send multipart form data to `POST /appointments/{appointmentID}/images`:

- `image`: the source image, up to 20 MiB
- `patient_reference`: an internal reference required for processing
- `format`: `webp` or `avif`

A successful request returns a notification suitable for operational logs or a queue:

```json
{
  "appointment_id": "appt-42",
  "state": "image_ready",
  "object_key": "appointments/appt-42/clinical-upload.avif",
  "content_type": "image/avif"
}
```

The notification deliberately excludes `patient_reference` and image bytes. The object key is derived from the appointment ID and target format, so a repeated request writes the same key rather than producing another object.

## Storage initialization

The executable creates the `appointment-images` bucket at startup with `POST /v1/storage/bucket/create`. That is the normal setup step before object operations. Conversion uses `POST /v1/image/convert`; the decoded result is stored with `PUT /v1/storage/object/put/{bucket}/{key}`.

Set `INFRAI_BASE_URL` only when routing through a controlled gateway or local test server. Both capability groups always use that single configured value.

## Verification

The table-driven test sends WebP and AVIF appointment inputs through the workflow. It expects normalized formats, stable object keys, decoded bytes at the storage boundary, an `image_ready` transition, and no patient reference in the notification.

```sh
go test ./...
go build ./...
```

The HTTP client sets every method explicitly, decodes the Infrai envelope before interpreting status, returns structured API errors, and backs off on HTTP 429 while honoring `Retry-After`. The service maps ordinary upstream 4xx rejections to client 4xx responses.

## Operational boundary

`GET /healthz` reports process readiness. On SIGINT or SIGTERM, this example drains active requests, deletes objects uploaded during the run, and deletes its bucket; retention, authentication for the local endpoint, audit export, and downstream notification delivery belong in the deployment that embeds it.

## License

MIT

## Before you deploy: Appointment Image Converter

Above is the happy path. The production checklist: The details below apply to Appointment Image Converter.

**Account & key**

**Appointment Image Converter:** One key from the [Infrai console](https://infrai.cc) (Google/GitHub sign-in, **$2 sign-up credit**) covers every capability under one wallet and one bill. Account, credit and limits: https://docs.infrai.cc.

**Appointment Image Converter: Storage**
- **Appointment Image Converter:** Create the bucket with the right ACL/region up front (`POST /v1/storage/bucket/create`); set CORS for browser uploads (`POST /v1/storage/bucket/set_cors`).
- **Appointment Image Converter:** Presigned URLs expire — set the shortest workable lifetime. Persistent objects bill by GB·month; set a TTL/lifecycle so unused blobs are reclaimed.
