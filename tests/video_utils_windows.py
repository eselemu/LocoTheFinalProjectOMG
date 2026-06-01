# video_utils_windows.py
#
# Extract frames from a video:
# python .\tests\video_utils_windows.py -action extract .\tests\input.mp4 .\tests\frames
#
# Join frames into a video:
# python .\tests\video_utils_windows.py -action join .\tests\filtered.mp4 .\tests\filtered-frames

import argparse
import cv2
import glob
import os


def extract_frames(video, frames_path, max_frames=120, every_n_frames=5):
    """
    Extracts frames from a video and saves them as:
    0.png
    1.png
    2.png
    ...

    max_frames limits how many frames are extracted.
    every_n_frames controls sampling. For example:
    every_n_frames=5 means it saves 1 frame every 5 video frames.
    """

    if not os.path.isfile(video):
        print(f"[ERROR] Video file does not exist: {video}")
        return

    if not os.path.isdir(frames_path):
        os.makedirs(frames_path)

    video_capture = cv2.VideoCapture(video)

    if not video_capture.isOpened():
        print(f"[ERROR] Could not open video: {video}")
        return

    saved_count = 0
    read_count = 0

    while True:
        success, image = video_capture.read()

        if not success:
            break

        if read_count % every_n_frames == 0:
            output_path = os.path.join(frames_path, f"{saved_count}.png")
            cv2.imwrite(output_path, image)
            print(f"[EXTRACT] Saved frame {saved_count}: {output_path}")
            saved_count += 1

        read_count += 1

        if saved_count >= max_frames:
            break

    video_capture.release()

    print()
    print("[SUMMARY]")
    print(f"Video frames read: {read_count}")
    print(f"PNG frames saved: {saved_count}")
    print(f"Output folder: {frames_path}")


def get_sorted_frames(frames_path):
    frames = glob.glob(os.path.join(frames_path, "*.png"))

    def frame_number(path):
        name = os.path.splitext(os.path.basename(path))[0]
        try:
            return int(name)
        except ValueError:
            return 0

    frames.sort(key=frame_number)
    return frames


def join_frames(frames_path, output):
    """
    Joins PNG frames from a directory into an MP4 video.
    """

    if not os.path.isdir(frames_path):
        print(f"[ERROR] Frames path does not exist: {frames_path}")
        return

    frames = get_sorted_frames(frames_path)

    if not frames:
        print("[ERROR] No PNG frames found.")
        return

    first = cv2.imread(frames[0])

    if first is None:
        print("[ERROR] Could not read first frame.")
        return

    height, width, layers = first.shape
    size = (width, height)

    fourcc = cv2.VideoWriter_fourcc(*"mp4v")
    out = cv2.VideoWriter(output, fourcc, 30.0, size)

    print(f"[JOIN] Joining {len(frames)} frames into video: {output}")

    for frame_path in frames:
        print(f"[JOIN] Adding frame: {frame_path}")

        image = cv2.imread(frame_path)

        if image is None:
            print(f"[WARNING] Skipping bad frame: {frame_path}")
            continue

        if (image.shape[1], image.shape[0]) != size:
            image = cv2.resize(image, size)

        out.write(image)

    out.release()

    print()
    print("[SUMMARY]")
    print(f"Output video created: {output}")


if __name__ == "__main__":
    parser = argparse.ArgumentParser()

    parser.add_argument(
        "-action",
        default="extract",
        help="extract or join"
    )

    parser.add_argument(
        "video",
        help="Input video path when extracting, output video path when joining"
    )

    parser.add_argument(
        "frames_path",
        help="Frames folder path"
    )

    parser.add_argument(
        "-max-frames",
        type=int,
        default=120,
        help="Maximum number of frames to extract"
    )

    parser.add_argument(
        "-every-n-frames",
        type=int,
        default=5,
        help="Extract one frame every N frames"
    )

    args = parser.parse_args()

    if args.action == "extract":
        extract_frames(
            args.video,
            args.frames_path,
            max_frames=args.max_frames,
            every_n_frames=args.every_n_frames
        )

    elif args.action == "join":
        join_frames(args.frames_path, args.video)

    else:
        parser.print_help()