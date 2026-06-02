# User Guide

## Installation

Install Go 1.24 or newer, then fetch dependencies:

```bash
go mod tidy
```

The project uses these main folders:

- `cmd/server`: starts the master API/controller/scheduler service.
- `api`: HTTP API implementation.
- `controller`: sessions, workload records, image metadata, and worker metrics.
- `scheduler`: smart worker selection and gRPC dispatch.
- `worker`: runnable worker node and image filters.
- `images`: sample images that can be used for testing.

## Configuration

Start the master node:

```bash
go run ./cmd/server \
  --addr :8080 \
  --api-base-url http://localhost:8080 \
  --data-dir data/images \
  --user user \
  --password password
```

Flags:

- `--addr`: HTTP listen address.
- `--api-base-url`: URL workers use to download and upload images.
- `--data-dir`: directory where original and filtered images are stored.
- `--user` and `--password`: credentials used by `/login`.

Start one or more workers:

```bash
cd worker
go run . --controller localhost:8080 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

Worker flags:

- `--controller`: controller host and port, with or without `http://`.
- `--worker-name`: stable worker name shown in `/status`.
- `--tags`: comma-separated capabilities used by the scheduler.
- `--gpu`: advertises GPU availability to the scheduler.
- `--grpc-address`: worker gRPC listen address. The default is `127.0.0.1:0`, which chooses a free local port.

When a worker starts, it registers with the controller and receives a connection acknowledgement, API endpoint, and API token. It then sends periodic CPU, memory, and running job heartbeats.

## API Usage

All responses are JSON except `/images/{image_id}`, which returns the image file. All endpoints except `/login` and `/addUser` require a bearer token.

Create a new user account:
```bash
curl -s \
  -H "Content-Type: application/json" \
  -X POST \
  -d '{"username":"<username>","password":"<password>"}' \
  localhost:8080/addUser
```
Login:

```bash
TOKEN=$(curl -s -X POST -u <user>:<password> localhost:8080/login | jq -r .token)
```

Get system status:

```bash
curl -H "Authorization: Bearer $TOKEN" localhost:8080/status
```

Create a grayscale workload:

```bash
WORKLOAD_ID=$(curl -s \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -X POST \
  -d '{"filter":"grayscale","workload_name":"demo"}' \
  localhost:8080/workloads | jq -r .workload_id)
```

Upload an original image. This schedules a worker job automatically:

```bash
curl -s \
  -H "Authorization: Bearer $TOKEN" \
  -F "data=@images/Screenshot 2025-12-17 160455.png" \
  -F "workload_id=$WORKLOAD_ID" \
  -F "type=original" \
  localhost:8080/images
```

Get workload details and find filtered image IDs:

```bash
curl -H "Authorization: Bearer $TOKEN" localhost:8080/workloads/$WORKLOAD_ID
```

Download a filtered image:

```bash
curl \
  -H "Authorization: Bearer $TOKEN" \
  localhost:8080/images/<filtered_image_id> \
  --output filtered.png
```

Logout:

```bash
curl -X DELETE -H "Authorization: Bearer $TOKEN" localhost:8080/logout
```

## Expected Workflow

1. Start the master node.
2. Start at least one worker.
3. (Optional) Create a new user account via `/addUser` if not using the default admin credentials
4. Login to receive a token.
5. Create a workload with `grayscale` or `blur`.
6. Upload one or more images with `type=original`.
7. Poll `/workloads/{workload_id}` until the status is `completed`.
8. Download each ID listed in `filtered_images`.

The scheduler chooses the lowest-cost connected worker by combining CPU utilization, memory utilization, running job count, tag match, and GPU availability.
