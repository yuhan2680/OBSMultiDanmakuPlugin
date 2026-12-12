"""Create or verify the small, fully synthetic OBS A/V alignment clip.

Regeneration needs FFmpeg. The bundled MP4 contains no external media,
typefaces, microphone or desktop capture. Run with --make to regenerate.
"""
import argparse
from array import array
import json
from pathlib import Path
import subprocess
import sys
import tempfile

DEST = Path(__file__).resolve().parents[1] / "docs/media/sync.mp4"
FPS, SECONDS, RATE = 30, 10, 48000
# Vary onsets so an exact one-second offset cannot look like perfect sync.
# Every pair of consecutive gaps is unique across the ten-second loop.
# Keep in step with internal/synccheck. The decoder test uses the shipped clip.
START = (12, 18, 6, 18, 6, 6, 18, 12, 6, 12)
LENGTH = 5


def pattern():
    filters = ["color=c=0x101628:s=1280x720:r=30"]

    def rect(x, y, w, h, colour, gate=""):
        box = f"drawbox=x={x}:y={y}:w={w}:h={h}:color=0x{colour}:t=fill"
        if gate:
            box += f":enable='{gate}'"
        filters.append(box)

    def digit(x, y, value, size, gate=""):
        segments = ["abcdef", "bc", "abdeg", "abcdg", "bcfg", "acdfg",
                    "acdefg", "abc", "abcdefg", "abcdfg"]
        for name, dx, dy, w, h in [
            ("a", 1, 0, 4, 1), ("b", 5, 1, 1, 4), ("c", 5, 6, 1, 4),
            ("d", 1, 10, 4, 1), ("e", 0, 6, 1, 4), ("f", 0, 1, 1, 4),
            ("g", 1, 5, 4, 1),
        ]:
            if name in segments[value]:
                rect(x + dx * size, y + dy * size, w * size, h * size, "F0F4FA", gate)

    pulse = "+".join(f"between(n,{n*FPS+at},{n*FPS+at+LENGTH-1})" for n, at in enumerate(START))
    rect(72, 72, 1136, 576, "1A2338")
    for n, colour in enumerate(["E0E5EA", "F3C657", "55D3DB", "6ACC87", "9878E2", "F67273", "5074E7"]):
        rect(108 + n*152, 108, 148, 32, colour)
    # The double-ring flash is at the frame centre. 400 ms of lead-in
    # keeps the pulse away from the seek boundary of a looping OBS source.
    rect(484, 204, 312, 312, "30405D")
    rect(484, 204, 312, 312, "4EDCC4", pulse)
    rect(496, 216, 288, 288, "101628")
    rect(520, 240, 240, 240, "26344D")
    rect(520, 240, 240, 240, "FFFFFF", pulse)
    digit(138, 272, 0, 16)
    for n in range(SECONDS):
        digit(266, 272, n, 16, f"between(n,{n*FPS},{(n+1)*FPS-1})")
        rect(108+n*106, 580, 98, 24, "354360")
        rect(108+n*106, 580, 98, 24, "7390FF", f"gte(n,{n*FPS})")
    # The cursor advances by one slot per video frame. The five teal slots
    # mark the precise 5/30 second audio window, visible on a paused player.
    for n in range(FPS):
        x = 892 + (n % 10) * 28
        y = 264 + (n // 10) * 72
        rect(x, y, 20, 48, "354360")
        active = "+".join(f"between(n,{sec*FPS},{(sec+1)*FPS-1})"
                          for sec, at in enumerate(START) if at <= n < at+LENGTH)
        if active:
            rect(x, y, 20, 48, "247966", active)
        rect(x, y, 20, 48, "FFFFFF", f"eq(mod(n,30),{n})")
    return ",".join(filters)


def create(output):
    # Use a filter script rather than exceeding the Windows command line limit.
    with tempfile.TemporaryDirectory() as temp:
        f = Path(temp) / "test.ffgraph"
        ramps = []
        for sec, at in enumerate(START):
            start = sec + at / FPS
            end = sec + (at + LENGTH) / FPS
            ramps.append(f"if(between(t,{start},{end}),min(1,(t-{start})*200)*min(1,({end}-t)*200),0)")
        f.write_text(pattern() + "[v];\n" +
                     "aevalsrc='0.18*sin(2*PI*880*t)*(" + "+".join(ramps) + ")':s=48000[a]\n",
                     encoding="ascii")
        output.parent.mkdir(parents=True, exist_ok=True)
        subprocess.run(["ffmpeg", "-nostdin", "-loglevel", "error", "-/filter_complex", str(f),
                        "-map", "[v]", "-map", "[a]", "-t", "10", "-pix_fmt", "yuv420p",
                        "-c:v", "libx264", "-threads", "2", "-g", "60", "-sc_threshold", "0",
                        "-crf", "17", "-c:a", "aac", "-profile:a", "aac_low", "-b:a", "160k",
                        "-ac", "2", "-map_metadata", "-1", "-movflags", "+faststart", "-y", str(output)],
                       check=True)


def verify(file):
    info = json.loads(subprocess.check_output(["ffprobe", "-v", "error", "-show_streams",
                                               "-of", "json", str(file)]))
    video, audio = info["streams"]
    assert (video["codec_name"], video["width"], video["height"], video["avg_frame_rate"]) == (
        "h264", 1280, 720, "30/1")
    assert (audio["codec_name"], audio["profile"], int(audio["sample_rate"]), audio["channels"]) == (
        "aac", "LC", RATE, 2)
    for stream in (audio, video):
        assert abs(float(stream["duration"]) - SECONDS) < 0.001
        assert abs(float(stream["start_time"])) < 0.001
    ffmpeg = ["ffmpeg", "-nostdin", "-loglevel", "error", "-threads", "2", "-i", str(file)]
    pixels = subprocess.check_output([*ffmpeg, "-an", "-vf", "crop=8:8:636:356,format=gray",
                                      "-f", "rawvideo", "-"])
    assert len(pixels) == SECONDS * FPS * 64
    samples = array("h", subprocess.check_output([*ffmpeg, "-vn", "-ac", "1", "-ar", str(RATE),
                                                 "-f", "s16le", "-"]))
    if sys.byteorder != "little":
        samples.byteswap()
    assert len(samples) >= RATE * SECONDS
    offsets = []
    for sec in range(SECONDS):
        flashes = [i for i in range(FPS) if pixels[(sec * FPS + i)*64] > 200]
        assert flashes == list(range(START[sec], START[sec]+LENGTH)), (sec, flashes)
        start = sec * RATE
        sound = [i for i, x in enumerate(samples[start:start+RATE]) if abs(x) > 1024]
        assert sound and abs(sound[-1] / RATE - (START[sec]+LENGTH) / FPS) < 0.005
        offsets.append(abs(sound[0] / RATE - flashes[0] / FPS))
    assert max(offsets) < 0.005
    print(f"Verified {len(offsets)} A/V pulses, peak onset difference {1000*max(offsets):.2f} ms")


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--make", action="store_true")
    opts = cli.parse_args()
    if opts.make:
        create(DEST)
    verify(DEST)
