# stress_test.py
#
# This script is used to stress test the Distributed and Parallel Image Processing system.
#
# It can:
# 1. Push many PNG frames to the API.
# 2. Pull filtered images from a workload.
#
# PowerShell examples:
#
# python .\tests\stress_test.py -action push -workload-id <WORKLOAD_ID> -token <TOKEN> -frames-path .\tests\frames
#
# python .\tests\stress_test.py -action pull -workload-id <WORKLOAD_ID> -token <TOKEN> -frames-path .\tests\filtered-frames

import argparse
import glob
import json
import os
import time
import requests


WORKLOADS_API_ENDPOINT = "http://localhost:8080/workloads"
IMAGES_API_ENDPOINT = "http://localhost:8080/images"


def get_png_frames(frames_path):
    """
    Returns all PNG frames sorted by numeric filename.

    Expected names:
    0.png
    1.png
    2.png
    ...
    """

    frames = glob.glob(os.path.join(frames_path, "*.png"))

    def frame_number(path):
        name = os.path.splitext(os.path.basename(path))[0]
        try:
            return int(name)
        except ValueError:
            return 0

    frames.sort(key=frame_number)
    return frames


def push_images(frames_path, workload_id, token):
    """
    Sends all PNG frames from frames_path to the API.

    Each frame is uploaded as type=original.
    The API should schedule each uploaded image automatically.
    """

    if not os.path.isdir(frames_path):
        print(f"[ERROR] Frames path does not exist: {frames_path}")
        return

    frames = get_png_frames(frames_path)

    if not frames:
        print(f"[ERROR] No PNG frames found in: {frames_path}")
        return

    headers = {
        "Authorization": f"Bearer {token}"
    }

    data = {
        "workload_id": workload_id,
        "type": "original"
    }

    print(f"[INFO] Found {len(frames)} frames to upload.")
    print(f"[INFO] Workload ID: {workload_id}")
    print()

    success_count = 0
    error_count = 0

    for index, image_path in enumerate(frames):
        print(f"[PUSH] Sending frame {index + 1}/{len(frames)}: {image_path}")

        try:
            with open(image_path, "rb") as image_file:
                files = {
                    "data": image_file
                }

                response = requests.post(
                    IMAGES_API_ENDPOINT,
                    files=files,
                    headers=headers,
                    data=data,
                    timeout=60
                )

            print(f"[PUSH] Status code: {response.status_code}")
            print(f"[PUSH] Response: {response.text}")

            if response.status_code in (200, 201):
                success_count += 1
            else:
                error_count += 1

        except Exception as error:
            print(f"[ERROR] Could not upload frame: {image_path}")
            print(f"[ERROR] {error}")
            error_count += 1

        print()

    print("[SUMMARY]")
    print(f"Uploaded successfully: {success_count}")
    print(f"Errors: {error_count}")


def get_workload(workload_id, token):
    """
    Gets workload details from the API.
    """

    headers = {
        "Authorization": f"Bearer {token}"
    }

    url = f"{WORKLOADS_API_ENDPOINT}/{workload_id}"

    response = requests.get(url, headers=headers, timeout=60)

    if response.status_code != 200:
        raise RuntimeError(
            f"Could not get workload. Status: {response.status_code}. Body: {response.text}"
        )

    return response.json()


def wait_for_workload(workload_id, token, timeout_seconds=300, interval_seconds=3):
    """
    Waits until the workload status is completed or until timeout is reached.
    """

    print(f"[WAIT] Waiting for workload {workload_id} to complete...")

    start_time = time.time()

    while True:
        workload = get_workload(workload_id, token)

        status = workload.get("status")
        running_jobs = workload.get("running_jobs")
        filtered_images = workload.get("filtered_images", [])

        print(
            f"[WAIT] status={status}, "
            f"running_jobs={running_jobs}, "
            f"filtered_images={len(filtered_images)}"
        )

        if status == "completed":
            print("[WAIT] Workload completed.")
            return workload

        elapsed = time.time() - start_time

        if elapsed > timeout_seconds:
            print("[WAIT] Timeout reached. Returning last workload state.")
            return workload

        time.sleep(interval_seconds)


def pull_images(frames_path, workload_id, token):
    """
    Downloads all filtered images listed in the workload's filtered_images field.

    This version is compatible with APIs that expose:
    GET /workloads/{workload_id}
    GET /images/{image_id}
    """

    if not os.path.isdir(frames_path):
        os.makedirs(frames_path)

    headers = {
        "Authorization": f"Bearer {token}"
    }

    workload = get_workload(workload_id, token)
    image_ids = workload.get("filtered_images", [])

    if not image_ids:
        print("[ERROR] No filtered images found in workload.")
        print(json.dumps(workload, indent=2))
        return

    print(f"[INFO] Found {len(image_ids)} filtered images to download.")
    print()

    success_count = 0
    error_count = 0

    for index, image_id in enumerate(image_ids):
        image_url = f"{IMAGES_API_ENDPOINT}/{image_id}"
        image_path = os.path.join(frames_path, f"{index}.png")

        print(f"[PULL] Downloading filtered frame {index + 1}/{len(image_ids)}")
        print(f"[PULL] URL: {image_url}")
        print(f"[PULL] Output: {image_path}")

        try:
            response = requests.get(
                image_url,
                headers=headers,
                allow_redirects=True,
                timeout=60
            )

            print(f"[PULL] Status code: {response.status_code}")

            if response.status_code == 200:
                with open(image_path, "wb") as output_file:
                    output_file.write(response.content)

                success_count += 1
            else:
                print(f"[PULL] Response: {response.text}")
                error_count += 1

        except Exception as error:
            print(f"[ERROR] Could not download image: {image_id}")
            print(f"[ERROR] {error}")
            error_count += 1

        print()

    print("[SUMMARY]")
    print(f"Downloaded successfully: {success_count}")
    print(f"Errors: {error_count}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()

    parser.add_argument(
        "-action",
        default="push",
        help="push, pull, or wait"
    )

    parser.add_argument(
        "-workload-id",
        required=True,
        help="Workload identifier"
    )

    parser.add_argument(
        "-token",
        required=True,
        help="API token"
    )

    parser.add_argument(
        "-frames-path",
        default="frames",
        help="Frames directory path"
    )

    parser.add_argument(
        "-timeout",
        type=int,
        default=300,
        help="Timeout in seconds when waiting for workload completion"
    )

    args = parser.parse_args()

    if args.action == "push":
        push_images(args.frames_path, args.workload_id, args.token)

    elif args.action == "pull":
        pull_images(args.frames_path, args.workload_id, args.token)

    elif args.action == "wait":
        wait_for_workload(args.workload_id, args.token, args.timeout)

    else:
        parser.print_help()