"""Measure an isolated Linux media soak and verify the requested CPU/RAM limits."""
import argparse
import csv
import hashlib
import json
import os
from pathlib import Path
import signal
import subprocess
import tempfile
import time

from smoke import exercise

GIB = 1 << 30
MIB = 1 << 20


def limits(mode):
    cpus = sorted(os.sched_getaffinity(0))
    meminfo = dict(line.split(":", 1) for line in Path("/proc/meminfo").read_text().splitlines())
    memory = int(meminfo["MemTotal"].split()[0]) * 1024
    swap_total = int(meminfo["SwapTotal"].split()[0]) * 1024
    data = {"mode": mode, "allowed_cpu_ids": cpus, "kernel_memory_bytes": memory,
            "kernel_swap_bytes": swap_total, "kernel": os.uname().release}
    if len(cpus) != 4:
        raise RuntimeError("Expected exactly four available CPUs")
    if mode == "vm":
        online = Path("/sys/devices/system/cpu/online").read_text().strip()
        if online != "0-3" or not 7.5 * GIB <= memory <= 8 * GIB or swap_total:
            raise RuntimeError("Use a guest configured with four vCPUs, 8192 MiB RAM and no swap")
        data["virtualization"] = subprocess.check_output(["systemd-detect-virt", "--vm"], text=True).strip()
    else:
        path = next(v[3:] for v in Path("/proc/self/cgroup").read_text().splitlines() if v.startswith("0::"))
        group = Path("/sys/fs/cgroup") / path.lstrip("/")
        budget, period = (group / "cpu.max").read_text().split()
        mem_max = (group / "memory.max").read_text().strip()
        swap = (group / "memory.swap.max").read_text().strip()
        if budget == "max" or int(budget) != 4 * int(period) or mem_max != str(8 * GIB) or swap != "0":
            raise RuntimeError("Expected cgroup v2 CPUQuota=400%, MemoryMax=8G and MemorySwapMax=0")
        data.update(cpu_max=f"{budget} {period}", memory_max_bytes=int(mem_max), swap_max_bytes=0)
    return data


def snapshot(pid):
    proc = Path("/proc") / str(pid)
    fields = (proc / "stat").read_text().rsplit(")", 1)[1].split()
    if fields[0] == "Z":
        return None
    return ((int(fields[11]) + int(fields[12])) / os.sysconf("SC_CLK_TCK"),
            int(fields[21]) * os.sysconf("SC_PAGE_SIZE"), len(list((proc / "fd").iterdir())),
            int(fields[17]))


def checksum(path):
    with path.open("rb") as file:
        return hashlib.file_digest(file, "sha256").hexdigest()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=("vm", "cgroup"), required=True)
    parser.add_argument("--workload", choices=("soak", "churn"), default="soak")
    parser.add_argument("--duration", choices=("150s", "4h"), default="4h")
    parser.add_argument("--media", type=Path, required=True)
    parser.add_argument("--app", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    a = parser.parse_args()
    env = limits(a.mode)
    env["ffmpeg"] = subprocess.check_output(["ffmpeg", "-version"], text=True).splitlines()[0]
    env["media_test_sha256"] = checksum(a.media)
    env["application_sha256"] = checksum(a.app)
    a.out.mkdir(parents=True, exist_ok=False)
    (a.out / "environment.json").write_text(json.dumps(env, indent=2))
    if a.workload == "soak":
        with tempfile.TemporaryDirectory() as root:
            boot = exercise(a.app.resolve(), Path(root), startup_only=True)
        (a.out / "startup.json").write_text(json.dumps(boot, indent=2))
        if boot["startup_seconds"] > 5 or boot["shutdown_seconds"] > 10:
            raise RuntimeError("Standalone application startup or shutdown exceeded budget")
        child_env = dict(os.environ, MULTISTREAM_SOAK=a.duration, GOMAXPROCS="4")
        seconds = 14400 if a.duration == "4h" else 150
        test_name, limit = "TestSoak", seconds + 90
    else:
        child_env = dict(os.environ, MULTISTREAM_CHURN="32", GOMAXPROCS="4")
        test_name, limit, seconds = "TestRelayChurn", 480, 0
    listed = subprocess.check_output([str(a.media.resolve()), "-test.list=^" + test_name + "$"], text=True)
    if test_name not in listed.splitlines():
        raise RuntimeError("Rebuild the media test executable for the selected workload")
    points = []
    with (a.out / "test.log").open("w") as log, (a.out / "process.csv").open("w", newline="") as data:
        writer = csv.writer(data)
        writer.writerow(["elapsed_s", "cpu_s", "rss_bytes", "fd_count", "threads"])
        with subprocess.Popen([str(a.media.resolve()), "-test.v", "-test.run=^" + test_name + "$", "-test.timeout=5h"],
                              stdout=log, stderr=subprocess.STDOUT, env=child_env, start_new_session=True) as test:
            start = time.monotonic()
            try:
                while test.poll() is None:
                    elapsed = time.monotonic() - start
                    if elapsed > limit:
                        raise RuntimeError("Soak exceeded workload and shutdown allowance")
                    try:
                        point = snapshot(test.pid)
                    except FileNotFoundError:
                        point = None
                    if point is not None:
                        row = (round(elapsed, 3), *point)
                        writer.writerow(row)
                        data.flush()
                        if elapsed >= 10:
                            points.append(row)
                    time.sleep(1)
            finally:
                if test.poll() is None:
                    os.killpg(test.pid, signal.SIGKILL)
            if test.wait():
                raise RuntimeError("Media test failed; see test.log")
    if len(points) < 2 or points[-1][0] < seconds - 1:
        raise RuntimeError("Missing full-duration process measurements")
    first, last = points[0], points[-1]
    cpu = 100 * (last[1] - first[1]) / (4 * (last[0] - first[0]))
    rss = max(r[2] for r in points) / MIB
    summary = {"workload": a.workload, "elapsed_s": last[0], "samples_after_10s": len(points),
               "cpu_percent_of_4_vcpus": round(cpu, 3), "peak_sampled_rss_mib": round(rss, 2),
               "fd_first_last_max": [first[3], last[3], max(r[3] for r in points)],
               "threads_first_last_max": [first[4], last[4], max(r[4] for r in points)]}
    (a.out / "summary.json").write_text(json.dumps(summary, indent=2))
    print(json.dumps(summary, indent=2), flush=True)
    if cpu > 10 or rss > 200:
        raise RuntimeError("CPU or RSS exceeded the low-spec budget")


if __name__ == "__main__":
    main()
