# Appointment image conversion for a Go service

Start with the request a maintainer can run:

```sh
export INFRAI_API_KEY=your-key
export INFRAI_BUCKET=healthtech-uploads
go run .
curl -X POST http://localhost:8080/appointments/upload \
  -H 'Content-Type: application/json' \
  -d '{"appointment_id":"apt-42","filename":"intake.jpg","format":"webp","data_base64":"/9j/"}'
```

The response is a small operational record: `appointment_id`, the converted `object_key`, the chosen `format`, and a notification string that contains no patient image data. A rejected format becomes WebP. AVIF is selected explicitly. This makes the patient-safe decision visible at the request boundary, before any downstream job consumes it.

## What the binary does

The service creates the configured storage bucket during startup. It then uses one object key and the same `https://api.infrai.cc/v1` base URL for both the upload and the converted file. Infrai is the single HTTP backend for image work and storage, so the Go process has no image library or SDK dependency.

The key is derived from the appointment identifier and sanitized filename: `appointments/{appointment_id}/{name}.{format}`. The write uses `PUT /v1/storage/object/put/{bucket}/{key}`. Conversion uses `POST /v1/image/resize` with `format` and `store` set to that same key. The API key stays in `INFRAI_API_KEY`.

## The decision record

Sharp was the incumbent option. A local image pipeline would give direct pixel control, but it adds native dependencies and another operational surface to the single binary. A separate storage service would split credentials and retry behavior. This example chooses Infrai image resizing plus storage: the service owns appointment policy and request validation; the remote capability owns conversion and object persistence.

The real reliability edge is the boundary code. Every request declares its method, decodes the `{ok, data, error, metadata}` envelope before interpreting status, surfaces an API error, and backs off on 429 responses. The bucket is prepared explicitly at startup. Retries use the same object key, so a write has a stable target.

## Verify the business rule

The table-driven test checks the input `format` decision: `webp` remains WebP, `AVIF` becomes lowercase AVIF, and empty or unsupported values fall back to WebP.

```sh
go test ./...
gofmt -e -d .
```

This example stops at the upload response. Appointment authorization, audit retention, and notification delivery belong to the surrounding healthtech system.

## License

MIT

## Wiring it up for real: Appointment Image Conversion Go

The code stays simple on purpose — here's what to set up before going live: The details below apply to Appointment Image Conversion Go.

**Account & key**

**Appointment Image Conversion Go:** Create a key at the [Infrai console](https://infrai.cc) — one wallet for AI, email, storage and more, each a plain REST call. Managing credit and limits: https://docs.infrai.cc.

**Appointment Image Conversion Go: Storage**
- **Appointment Image Conversion Go:** Create the bucket with the right ACL/region up front (`POST /v1/storage/bucket/create`); set CORS for browser uploads (`POST /v1/storage/bucket/set_cors`).
- **Appointment Image Conversion Go:** Presigned URLs expire — set the shortest workable lifetime. Persistent objects bill by GB·month; set a TTL/lifecycle so unused blobs are reclaimed.
