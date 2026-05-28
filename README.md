# Distributed and Parallel Image Processing

DPIP is a Go implementation of a token-authenticated image processing system with four separated components:

- `api`: HTTP endpoints for login, workload management, image upload, image download, and system status.
- `controller`: thread-safe datastore for sessions, workloads, images, worker registrations, and worker resource metrics.
- `scheduler`: worker selection based on CPU, memory, GPU availability, tags, and running job count. It dispatches jobs through gRPC.
- `worker`: self-running worker process that registers with the controller, sends heartbeats, downloads original images, applies filters, and uploads filtered results.

The system currently supports `grayscale` and `blur` filters.

## Running

See [user-guide.md](user-guide.md) for full installation, configuration, and API usage instructions.

Quick start:

```bash
go mod tidy
go run ./cmd/server --addr :8080 --api-base-url http://localhost:8080
```

In another terminal:

```bash
cd worker
go run . --controller localhost:8080 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

Default login credentials are `user:password`.

## Future Work

- Persist the controller datastore in SQLite or PostgreSQL so workloads and image metadata survive restarts.
- Add worker-side concurrency limits and queue depth reporting for larger clusters.
- Add more filters, including edge detection, resizing, and GPU-accelerated variants.
- Add TLS and separate worker/API credentials for production deployment.
