# User Guide

This guide explains how to install, configure, run, and test the Distributed and Parallel Image Processing system.

It includes two main workflows:

1. Running the normal image processing program.
2. Running the video processing demo using the tools inside the `tests/` folder.

---

# 1. Installation

Install Go 1.24 or newer.

Then, from the project root, fetch the project dependencies:

```bash
go mod tidy
```

The project uses these main folders:

```text
LocoTheFinalProjectOMG/
├── api/
├── cmd/
├── controller/
├── scheduler/
├── worker/
├── images/
├── tests/
├── go.mod
├── go.sum
├── README.md
└── user-guide.md
```

Main folder descriptions:

* `cmd/server`: starts the master API/controller/scheduler service.
* `api`: HTTP API implementation.
* `controller`: sessions, workload records, image metadata, and worker metrics.
* `scheduler`: smart worker selection and gRPC dispatch.
* `worker`: runnable worker node and image filters.
* `images`: sample images that can be used for testing.
* `tests`: tools used for stress testing and video processing.

---

# 2. Required Project Structure

The project should have a structure similar to this:

```text
LocoTheFinalProjectOMG/
├── api/
├── cmd/
├── controller/
├── scheduler/
├── worker/
├── images/
├── tests/
│   ├── requirements.txt
│   ├── stress_test.py
│   ├── video_utils_windows.py
│   ├── video_utils_linux.py
│   └── input.mp4
├── go.mod
├── go.sum
├── README.md
└── user-guide.md
```

The `input.mp4` file is only necessary for the video demo. It can be any short video.

A 5 to 10 second video is recommended for a fast test.

---

# 3. Start the Master Node

Open a terminal in the project root.

Run:

```bash
go run ./cmd/server \
  --addr :8080 \
  --api-base-url http://localhost:8080 \
  --data-dir data/images \
  --user user \
  --password password
```

On Windows PowerShell, you can also run it in one line:

```powershell
go run ./cmd/server --addr :8080 --api-base-url http://localhost:8080 --data-dir data/images --user user --password password
```

Expected result:

```text
server listening on :8080
```

Keep this terminal open.

This process starts the master node, which includes:

* API
* Controller
* Scheduler

## Master Node Flags

* `--addr`: HTTP listen address.
* `--api-base-url`: URL workers use to download and upload images.
* `--data-dir`: directory where original and filtered images are stored.
* `--user`: username used by `/login`.
* `--password`: password used by `/login`.

---

# 4. Start One Worker Node

Open another terminal.

Go to the project root:

```bash
cd path/to/LocoTheFinalProjectOMG
```

Then enter the worker folder:

```bash
cd worker
```

Run the worker:

```bash
go run . --controller localhost:8080 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

Expected result:

```text
worker worker-1 registered as wrk_xxxxx: connected
worker gRPC listening on 127.0.0.1:xxxxx
```

Keep this terminal open.

This confirms that the worker connected to the master node and is ready to receive image processing jobs.

## Worker Flags

* `--controller`: controller host and port, with or without `http://`.
* `--worker-name`: stable worker name shown in `/status`.
* `--tags`: comma-separated capabilities used by the scheduler.
* `--gpu`: advertises GPU availability to the scheduler.
* `--grpc-address`: worker gRPC listen address. The default is `127.0.0.1:0`, which chooses a free local port.

When a worker starts, it registers with the controller and receives a connection acknowledgement, API endpoint, and API token.

After that, it sends periodic CPU, memory, and running job heartbeats.

---

# 5. Optional: Start a Second Worker Node

To demonstrate distributed processing with more than one worker, open another terminal and run:

```bash
cd path/to/LocoTheFinalProjectOMG/worker
go run . --controller localhost:8080 --worker-name worker-2 --tags image,grayscale,blur
```

Expected result:

```text
worker worker-2 registered as wrk_xxxxx: connected
worker gRPC listening on 127.0.0.1:xxxxx
```

Running multiple workers helps demonstrate that the scheduler can assign jobs to available worker nodes.

---

# 6. API Usage

All responses are JSON except `/images/{image_id}`, which returns the image file.

All endpoints except `/login` and `/addUser` require a bearer token.

---

## 6.1 Create a New User Account

```bash
curl -s \
  -H "Content-Type: application/json" \
  -X POST \
  -d '{"username":"<username>","password":"<password>"}' \
  localhost:8080/addUser
```

Example:

```bash
curl -s \
  -H "Content-Type: application/json" \
  -X POST \
  -d '{"username":"demo","password":"demo123"}' \
  localhost:8080/addUser
```

---

## 6.2 Login

On Linux or macOS:

```bash
TOKEN=$(curl -s -X POST -u user:password localhost:8080/login | jq -r .token)
```

On Windows PowerShell:

```powershell
$response = curl.exe -s -X POST -u user:password http://localhost:8080/login | ConvertFrom-Json
$TOKEN = $response.token
$TOKEN
```

Expected result:

```text
tok_xxxxxxxxxxxxx
```

Important for Windows PowerShell:

Use:

```powershell
curl.exe
```

Do not use:

```powershell
curl
```

PowerShell treats `curl` as an alias for `Invoke-WebRequest`, which can cause errors with parameters like `-u` and `-H`.

---

## 6.3 Get System Status

On Linux or macOS:

```bash
curl -H "Authorization: Bearer $TOKEN" localhost:8080/status
```

On Windows PowerShell:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/status
```

Expected result:

```json
{
  "system_name": "DPIP",
  "server_time": "...",
  "active_workloads": [],
  "workers": [
    {
      "name": "worker-1",
      "tags": ["image", "grayscale", "blur"],
      "running_jobs": 0
    }
  ]
}
```

If two workers are running, both should appear in the `workers` array.

---

## 6.4 Create a Workload

A workload represents a group of images that will be processed with the same filter.

Create a grayscale workload:

On Linux or macOS:

```bash
WORKLOAD_ID=$(curl -s \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -X POST \
  -d '{"filter":"grayscale","workload_name":"demo"}' \
  localhost:8080/workloads | jq -r .workload_id)
```

On Windows PowerShell:

```powershell
$response = curl.exe -s -H "Content-Type: application/json" `
  -H "Authorization: Bearer $TOKEN" `
  -X POST `
  -d '{\"filter\":\"grayscale\",\"workload_name\":\"demo\"}' `
  http://localhost:8080/workloads | ConvertFrom-Json

$WORKLOAD_ID = $response.workload_id
$WORKLOAD_ID
```

Expected result:

```text
wrkld_xxxxxxxxx
```

You can also create a blur workload:

```json
{
  "filter": "blur",
  "workload_name": "demo_blur"
}
```

---

## 6.5 Upload an Original Image

Uploading an original image automatically schedules a worker job.

On Linux or macOS:

```bash
curl -s \
  -H "Authorization: Bearer $TOKEN" \
  -F "data=@images/Screenshot 2025-12-17 160455.png" \
  -F "workload_id=$WORKLOAD_ID" \
  -F "type=original" \
  localhost:8080/images
```

On Windows PowerShell:

```powershell
curl.exe -s `
  -H "Authorization: Bearer $TOKEN" `
  -F "data=@images/Screenshot 2025-12-17 160455.png" `
  -F "workload_id=$WORKLOAD_ID" `
  -F "type=original" `
  http://localhost:8080/images
```

Expected result:

```json
{
  "workload_id": "wrkld_xxxxxxxxx",
  "image_id": "img_xxxxxxxxx",
  "type": "original"
}
```

At this point:

1. The API receives the image.
2. The scheduler selects a worker.
3. The worker downloads the image.
4. The worker applies the selected filter.
5. The worker uploads the filtered image back to the API.

---

## 6.6 Get Workload Details

Use this endpoint to check the workload status and find filtered image IDs.

On Linux or macOS:

```bash
curl -H "Authorization: Bearer $TOKEN" localhost:8080/workloads/$WORKLOAD_ID
```

On Windows PowerShell:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/workloads/$WORKLOAD_ID
```

Expected result:

```json
{
  "workload_id": "wrkld_xxxxxxxxx",
  "workload_name": "demo",
  "filter": "grayscale",
  "status": "completed",
  "original_images": [
    "img_original_xxxxx"
  ],
  "filtered_images": [
    "img_filtered_xxxxx"
  ]
}
```

The important field is:

```json
"filtered_images"
```

Those IDs are used to download the processed images.

---

## 6.7 Download a Filtered Image

On Linux or macOS:

```bash
curl \
  -H "Authorization: Bearer $TOKEN" \
  localhost:8080/images/<filtered_image_id> \
  --output filtered.png
```

On Windows PowerShell:

```powershell
curl.exe `
  -H "Authorization: Bearer $TOKEN" `
  http://localhost:8080/images/<filtered_image_id> `
  --output filtered.png
```

Replace:

```text
<filtered_image_id>
```

with one of the IDs shown in `filtered_images`.

---

## 6.8 Logout

On Linux or macOS:

```bash
curl -X DELETE -H "Authorization: Bearer $TOKEN" localhost:8080/logout
```

On Windows PowerShell:

```powershell
curl.exe -X DELETE -H "Authorization: Bearer $TOKEN" http://localhost:8080/logout
```

Expected result:

```json
{
  "logout_message": "logged out"
}
```

---

# 7. Normal Image Processing Workflow

The normal workflow is:

1. Start the master node.
2. Start at least one worker.
3. Optional: create a new user account via `/addUser`.
4. Login to receive a token.
5. Create a workload with `grayscale` or `blur`.
6. Upload one or more images with `type=original`.
7. Poll `/workloads/{workload_id}` until the status is `completed`.
8. Download each ID listed in `filtered_images`.
9. Logout.

The scheduler chooses the lowest-cost connected worker by combining:

* CPU utilization.
* Memory utilization.
* Running job count.
* Tag match.
* GPU availability.

---

# 8. Video Processing Demo Using `tests/` Tools

This section explains how to use the provided test tools to generate a filtered video using the Distributed and Parallel Image Processing system.

The goal of this test is to demonstrate the complete distributed workflow:

```text
input video
→ extract video frames
→ upload frames to the API
→ scheduler dispatches jobs to worker nodes
→ workers filter the frames
→ download filtered frames
→ join filtered frames into a new video
```

The final expected output is:

```text
tests/filtered_output.mp4
```

This file is the processed video generated from frames filtered by the worker nodes.

---

# 9. Install Python Dependencies for Video Demo

The video tools use Python packages such as:

* `opencv-python`
* `requests`

Open PowerShell in the project root and run:

```powershell
python -m pip install -r .\tests\requirements.txt
```

If that does not work, try:

```powershell
py -m pip install -r .\tests\requirements.txt
```

Expected result:

```text
Successfully installed ...
```

---

# 10. Prepare the Input Video

Make sure the video exists at:

```text
tests/input.mp4
```

The video can be any short video.

Recommended:

* 5 to 10 seconds long.
* Simple video with visible movement.
* Small file size.
* Good lighting if it was recorded with a phone.

---

# 11. Extract Frames from the Input Video

Run this command from the project root:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 60 -every-n-frames 5
```

Expected result:

```text
[EXTRACT] Saved frame 0: .\tests\frames\0.png
[EXTRACT] Saved frame 1: .\tests\frames\1.png
[EXTRACT] Saved frame 2: .\tests\frames\2.png
...
[SUMMARY]
PNG frames saved: 60
```

After this step, the following folder should exist:

```text
tests/frames/
```

With frames like:

```text
0.png
1.png
2.png
...
59.png
```

## Notes

* `-max-frames 60` limits the test to 60 frames.
* `-every-n-frames 5` saves 1 frame every 5 frames from the original video.
* If the test is too slow, reduce `-max-frames` to `30`.

Example for a slower computer:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 30 -every-n-frames 10
```

---

# 12. Start the System for the Video Demo

Before processing the video frames, the system must be running.

You need:

1. The master node.
2. At least one worker node.
3. A valid API token.
4. A workload ID.

---

## 12.1 Start the Master Node

Open a new PowerShell terminal in the project root.

Run:

```powershell
go run ./cmd/server --addr :8080 --api-base-url http://localhost:8080 --data-dir data/images --user user --password password
```

Expected result:

```text
server listening on :8080
```

Keep this terminal open.

---

## 12.2 Start One Worker Node

Open another PowerShell terminal.

Go to the project root:

```powershell
cd "C:\path\to\LocoTheFinalProjectOMG"
```

Then enter the worker folder:

```powershell
cd worker
```

Run the worker:

```powershell
go run . --controller localhost:8080 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

Expected result:

```text
worker worker-1 registered as wrk_xxxxx: connected
worker gRPC listening on 127.0.0.1:xxxxx
```

Keep this terminal open.

---

## 12.3 Optional: Start a Second Worker Node

To demonstrate distributed processing with more than one worker, open another PowerShell terminal and run:

```powershell
cd "C:\path\to\LocoTheFinalProjectOMG\worker"
go run . --controller localhost:8080 --worker-name worker-2 --tags image,grayscale,blur
```

Expected result:

```text
worker worker-2 registered as wrk_xxxxx: connected
worker gRPC listening on 127.0.0.1:xxxxx
```

Running multiple workers helps demonstrate that the scheduler can assign jobs to available worker nodes.

---

# 13. Login and Save the API Token

Open another PowerShell terminal in the project root.

Run:

```powershell
$response = curl.exe -s -X POST -u user:password http://localhost:8080/login | ConvertFrom-Json
$TOKEN = $response.token
$TOKEN
```

Expected result:

```text
tok_xxxxxxxxxxxxx
```

This token is required for all authenticated API requests.

---

# 14. Check System Status

Run:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/status
```

Expected result:

```json
{
  "system_name": "DPIP",
  "server_time": "...",
  "active_workloads": [],
  "workers": [
    {
      "name": "worker-1",
      "tags": ["image", "grayscale", "blur"],
      "running_jobs": 0
    }
  ]
}
```

If two workers are running, both should appear in the `workers` array.

---

# 15. Create a Video Processing Workload

This example uses the `grayscale` filter because it is easy to visually verify in the final video.

Run:

```powershell
$response = curl.exe -s -H "Content-Type: application/json" `
  -H "Authorization: Bearer $TOKEN" `
  -X POST `
  -d '{\"filter\":\"grayscale\",\"workload_name\":\"video_demo\"}' `
  http://localhost:8080/workloads | ConvertFrom-Json

$WORKLOAD_ID = $response.workload_id
$WORKLOAD_ID
```

Expected result:

```text
wrkld_xxxxxxxxx
```

Save this value.

It identifies the workload used for the video frames.

---

# 16. Upload All Video Frames to the API

Run:

```powershell
python .\tests\stress_test.py -action push -workload-id $WORKLOAD_ID -token $TOKEN -frames-path .\tests\frames
```

Expected result:

```text
[INFO] Found 60 frames to upload.

[PUSH] Sending frame 1/60: .\tests\frames\0.png
[PUSH] Status code: 200
[PUSH] Response: {"workload_id":"...","image_id":"...","type":"original"}

[PUSH] Sending frame 2/60: .\tests\frames\1.png
[PUSH] Status code: 200
...

[SUMMARY]
Uploaded successfully: 60
Errors: 0
```

At this point:

1. The API receives the original frame.
2. The scheduler selects a worker.
3. The worker downloads the frame.
4. The worker applies the filter.
5. The worker uploads the filtered image back to the API.

The worker terminal should show activity while frames are being processed.

---

# 17. Wait Until the Workload is Completed

Run:

```powershell
python .\tests\stress_test.py -action wait -workload-id $WORKLOAD_ID -token $TOKEN -frames-path .\tests\frames -timeout 300
```

Expected result:

```text
[WAIT] status=running, running_jobs=3, filtered_images=20
[WAIT] status=running, running_jobs=1, filtered_images=55
[WAIT] status=completed, running_jobs=0, filtered_images=60
[WAIT] Workload completed.
```

The important part is:

```text
status=completed
```

and:

```text
filtered_images=60
```

The number of filtered images should match the number of uploaded frames.

You can also check manually with:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/workloads/$WORKLOAD_ID
```

---

# 18. Download the Filtered Frames

Run:

```powershell
python .\tests\stress_test.py -action pull -workload-id $WORKLOAD_ID -token $TOKEN -frames-path .\tests\filtered-frames
```

Expected result:

```text
[INFO] Found 60 filtered images to download.

[PULL] Downloading filtered frame 1/60
[PULL] Status code: 200

[PULL] Downloading filtered frame 2/60
[PULL] Status code: 200
...

[SUMMARY]
Downloaded successfully: 60
Errors: 0
```

After this step, the following folder should exist:

```text
tests/filtered-frames/
```

With files like:

```text
0.png
1.png
2.png
...
59.png
```

---

# 19. Join the Filtered Frames into a Video

Run:

```powershell
python .\tests\video_utils_windows.py -action join .\tests\filtered_output.mp4 .\tests\filtered-frames
```

Expected result:

```text
[JOIN] Joining 60 frames into video: .\tests\filtered_output.mp4
[JOIN] Adding frame: .\tests\filtered-frames\0.png
[JOIN] Adding frame: .\tests\filtered-frames\1.png
...
[SUMMARY]
Output video created: .\tests\filtered_output.mp4
```

The final output should be:

```text
tests/filtered_output.mp4
```

Open this video to verify that the filter was applied correctly.

If the selected filter was `grayscale`, the video should appear in black and white.

---

# 20. Logout

Run:

```powershell
curl.exe -X DELETE -H "Authorization: Bearer $TOKEN" http://localhost:8080/logout
```

Expected result:

```json
{
  "logout_message": "logged out"
}
```

---

# 21. Complete Video Demo Command Summary

Before running these commands, make sure:

* The master node is running.
* At least one worker node is running.
* The video exists at `tests/input.mp4`.

```powershell
# Install dependencies
python -m pip install -r .\tests\requirements.txt

# Extract video frames
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 60 -every-n-frames 5

# Login
$response = curl.exe -s -X POST -u user:password http://localhost:8080/login | ConvertFrom-Json
$TOKEN = $response.token

# Check system status
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/status

# Create workload
$response = curl.exe -s -H "Content-Type: application/json" `
  -H "Authorization: Bearer $TOKEN" `
  -X POST `
  -d '{\"filter\":\"grayscale\",\"workload_name\":\"video_demo\"}' `
  http://localhost:8080/workloads | ConvertFrom-Json

$WORKLOAD_ID = $response.workload_id

# Push frames to the API
python .\tests\stress_test.py -action push -workload-id $WORKLOAD_ID -token $TOKEN -frames-path .\tests\frames

# Wait for processing completion
python .\tests\stress_test.py -action wait -workload-id $WORKLOAD_ID -token $TOKEN -frames-path .\tests\frames -timeout 300

# Pull filtered frames
python .\tests\stress_test.py -action pull -workload-id $WORKLOAD_ID -token $TOKEN -frames-path .\tests\filtered-frames

# Join filtered frames into final video
python .\tests\video_utils_windows.py -action join .\tests\filtered_output.mp4 .\tests\filtered-frames

# Logout
curl.exe -X DELETE -H "Authorization: Bearer $TOKEN" http://localhost:8080/logout
```

---

# 22. Expected Final Evidence

After completing the video test, the following files and folders should exist:

```text
tests/input.mp4
tests/frames/
tests/filtered-frames/
tests/filtered_output.mp4
```

The most important file is:

```text
tests/filtered_output.mp4
```

This video demonstrates that:

* The original video was converted into image frames.
* The frames were uploaded to the API.
* The scheduler distributed the image processing jobs to workers.
* The worker nodes applied the selected filter.
* The filtered frames were downloaded.
* The filtered frames were joined into a final processed video.

---

# 23. Recommended Demo Setup

For a fast and safe demo:

* Use `grayscale`.
* Use a short video.
* Extract only 30 to 60 frames.
* Start at least 2 workers if possible.
* Keep the master node terminal visible.
* Keep worker terminals visible to show processing activity.
* Open the final `filtered_output.mp4` after it is generated.

Recommended extraction command:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 60 -every-n-frames 5
```

If the computer is slow:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 30 -every-n-frames 10
```

---

# 24. Troubleshooting

## PowerShell gives errors with `curl`

Use:

```powershell
curl.exe
```

Do not use:

```powershell
curl
```

PowerShell aliases `curl` to `Invoke-WebRequest`.

---

## The token is empty

Run login again:

```powershell
$response = curl.exe -s -X POST -u user:password http://localhost:8080/login | ConvertFrom-Json
$TOKEN = $response.token
$TOKEN
```

If `$TOKEN` prints nothing, check that:

* The master node is running.
* The credentials are correct.
* The server is listening on port `8080`.

---

## `/status` does not show workers

Make sure at least one worker is running:

```powershell
cd worker
go run . --controller localhost:8080 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

Then check status again:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/status
```

---

## Upload fails

Check that the extracted frames exist:

```text
tests/frames/0.png
tests/frames/1.png
tests/frames/2.png
```

If the folder is empty, run the extraction step again:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 60 -every-n-frames 5
```

---

## Workload stays in `running`

Check the worker terminal for errors.

Common causes:

* Worker is not running.
* Worker did not register correctly.
* Worker tags do not include the selected filter.
* The selected filter is unsupported.
* The API token expired or was not passed correctly.

You can check the workload manually:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/workloads/$WORKLOAD_ID
```

---

## No filtered images are downloaded

Check the workload manually:

```powershell
curl.exe -H "Authorization: Bearer $TOKEN" http://localhost:8080/workloads/$WORKLOAD_ID
```

Make sure the response includes:

```json
"status": "completed"
```

and:

```json
"filtered_images": [
  "img_xxxxx"
]
```

---

## Final video is not created

Check that this folder exists and contains PNG files:

```text
tests/filtered-frames/
```

Then run the join command again:

```powershell
python .\tests\video_utils_windows.py -action join .\tests\filtered_output.mp4 .\tests\filtered-frames
```

---

## Worker does not process images

Check that the worker was started with tags matching the workload filter.

For example, if the workload uses `grayscale`, the worker should include `grayscale` in its tags:

```powershell
go run . --controller localhost:8080 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

If the workload uses `blur`, the worker should include `blur`.

---

## Port 8080 is already in use

If port `8080` is already being used, either close the other process or start the server with another port.

Example:

```powershell
go run ./cmd/server --addr :8090 --api-base-url http://localhost:8090 --data-dir data/images --user user --password password
```

Then workers and API requests must also use the new port:

```powershell
go run . --controller localhost:8090 --worker-name worker-1 --tags image,grayscale,blur --gpu
```

---

# 25. Final Notes

For a normal image test, use the API commands from sections 6 and 7.

For a video demonstration, use the complete workflow from sections 8 to 23.

The video demo is useful because it shows the full distributed workflow in a visual way:

```text
video → frames → distributed image filtering → filtered frames → final video
```

The final file to show as evidence is:

```text
tests/filtered_output.mp4
```
