# Video Test Guide: Creating a Filtered Video with the `tests/` Tools

This guide explains how to use the provided test tools to generate a filtered video using the Distributed and Parallel Image Processing system.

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

## 1. Required Project Structure

Place the test tools inside a `tests/` folder in the root of the project:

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
│   └── input.mp4
├── go.mod
├── go.sum
├── README.md
├── user-guide.md
└── user_video_guide.md
```

The `input.mp4` file can be any short video. A 5 to 10 second video is recommended for a fast test.

---

## 2. Install Python Dependencies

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

The test tools use Python packages such as `opencv-python` for video frame extraction and video generation, and `requests` for calling the API.

---

## 3. Extract Frames from the Input Video

Make sure the video exists at:

```text
tests/input.mp4
```

Then run:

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

### Notes

- `-max-frames 60` limits the test to 60 frames.
- `-every-n-frames 5` saves 1 frame every 5 frames from the original video.
- If the test is too slow, reduce `-max-frames` to `30`.

Example:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 30 -every-n-frames 10
```

---

## 4. Start the Master Node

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

This process starts the master node, which includes:

- API
- Controller
- Scheduler

---

## 5. Start One Worker Node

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

This confirms that the worker connected to the master node and is ready to receive image processing jobs.

---

## 6. Optional: Start a Second Worker Node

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

## 7. Login and Save the API Token

Open another PowerShell terminal in the project root.

Important for Windows PowerShell:

Use `curl.exe`, not `curl`.

PowerShell treats `curl` as an alias for `Invoke-WebRequest`, which can cause errors with parameters like `-u` and `-H`.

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

## 8. Check System Status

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

## 9. Create a Video Processing Workload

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

Save this value. It identifies the workload used for the video frames.

---

## 10. Upload All Video Frames to the API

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

## 11. Wait Until the Workload is Completed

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

## 12. Download the Filtered Frames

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

## 13. Join the Filtered Frames into a Video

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

## 14. Logout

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

## 15. Complete Command Summary

Before running these commands, make sure:

- The master node is running.
- At least one worker node is running.
- The video exists at `tests/input.mp4`.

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

## 16. Expected Final Evidence

After completing the test, the following files and folders should exist:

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

- The original video was converted into image frames.
- The frames were uploaded to the API.
- The scheduler distributed the image processing jobs to workers.
- The worker nodes applied the selected filter.
- The filtered frames were downloaded.
- The filtered frames were joined into a final processed video.

---

## 17. Troubleshooting

### PowerShell gives errors with `curl`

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

### The token is empty

Run login again:

```powershell
$response = curl.exe -s -X POST -u user:password http://localhost:8080/login | ConvertFrom-Json
$TOKEN = $response.token
$TOKEN
```

If `$TOKEN` prints nothing, check that the master node is running and that the credentials are correct.

---

### `/status` does not show workers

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

### Upload fails

Check that extracted frames exist:

```text
tests/frames/0.png
tests/frames/1.png
tests/frames/2.png
```

If the folder is empty, run the extraction step again.

---

### Workload stays in `running`

Check the worker terminal for errors.

Common causes:

- Worker is not running.
- Worker did not register correctly.
- Worker tags do not include the selected filter.
- The selected filter is unsupported.
- The API token expired or was not passed correctly.

---

### No filtered images are downloaded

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

### Final video is not created

Check that this folder exists and contains PNG files:

```text
tests/filtered-frames/
```

Then run the join command again:

```powershell
python .\tests\video_utils_windows.py -action join .\tests\filtered_output.mp4 .\tests\filtered-frames
```

---

## 18. Recommended Demo Setup

For a fast and safe demo:

- Use `grayscale`.
- Use a short video.
- Extract only 30 to 60 frames.
- Start at least 2 workers if possible.
- Keep the master node terminal visible.
- Keep worker terminals visible to show processing activity.
- Open the final `filtered_output.mp4` after it is generated.

Recommended extraction command:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 60 -every-n-frames 5
```

If the computer is slow:

```powershell
python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames -max-frames 30 -every-n-frames 10
```
