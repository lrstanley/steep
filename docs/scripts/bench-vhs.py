#!/usr/bin/env python3
"""Times vhs and `reel run` on the same tapes, for docs/content/cli/vs-vhs.mdx.

Needs vhs (with ttyd and a Chromium it can find), reel, ffmpeg, and hyperfine 2
on PATH, and Linux, since memory is read from /proc. Each tape in
docs/tapes/bench runs once per format, with an Output line added: hyperfine
times it, and one more run samples its memory. Run by "task docs:bench":

    task docs:bench
    RUNS=10 FORMATS=gif TAPES="short long" task docs:bench

hyperfine's JSON and bench-vhs.json, the results with the versions and
machine, go to $OUT (docs/bench-results by default), and a table of them to
standard output. The page draws its charts from docs/fixtures/bench-vhs.json,
so copy a full run's bench-vhs.json there to update it.
"""

import json
import os
import pathlib
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import time

DOCS = pathlib.Path(__file__).resolve().parent.parent
RUNS = os.environ.get("RUNS", "5")
FORMATS = os.environ.get("FORMATS", "gif mp4").split()
TAPES = os.environ.get("TAPES", "short medium long").split()
OUT = pathlib.Path(os.environ.get("OUT", "bench-results")).resolve()
COMMANDS = {"vhs": ["vhs", "vhs.tape"], "reel": ["reel", "run", "reel.tape"]}


def output(*args, cwd=None):
    return subprocess.run(args, cwd=cwd, check=True, capture_output=True, text=True).stdout


def tree(root):
    """The pids of root and every process below it."""
    kids = {}
    for entry in os.listdir("/proc"):
        if not entry.isdigit():
            continue
        try:
            with open(f"/proc/{entry}/stat") as f:
                ppid = int(f.read().rsplit(")", 1)[1].split()[1])
        except (FileNotFoundError, ProcessLookupError):  # it exited while we looked.
            continue
        kids.setdefault(ppid, []).append(int(entry))
    pids, stack = [], [root]
    while stack:
        pid = stack.pop()
        pids.append(pid)
        stack.extend(kids.get(pid, []))
    return pids


def pss_kib(pid):
    try:
        with open(f"/proc/{pid}/smaps_rollup") as f:
            for line in f:
                if line.startswith("Pss:"):
                    return int(line.split()[1])
    except (FileNotFoundError, ProcessLookupError):  # it exited while we looked.
        pass
    except PermissionError:
        # A setuid helper, such as snap-confine as a snap's Chromium starts,
        # which execs into a process we can read right after.
        pass
    return 0


def peak_memory(cmd, cwd):
    """Runs cmd, and returns the peak PSS of its whole process tree in MiB, and
    the most processes it had at once. VHS runs vhs, ttyd, and a dozen Chromium
    processes, and a peak RSS, which is what hyperfine reports, only covers the
    largest of them."""
    proc = subprocess.Popen(cmd, cwd=cwd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    peak, processes = 0, 0
    while proc.poll() is None:
        pids = tree(proc.pid)
        peak = max(peak, sum(pss_kib(p) for p in pids))
        processes = max(processes, len(pids))
        time.sleep(0.05)
    if proc.returncode != 0:
        raise subprocess.CalledProcessError(proc.returncode, cmd)
    return peak / 1024, processes


def tape_length(tape, work):
    """How long the tape plays: the length of reel's recording of it, which
    both tools take at least."""
    output("reel", "run", str(tape), "-o", "length.cast", cwd=work)
    info = json.loads(output("reel", "info", "length.cast", "--json", cwd=work))
    # A Go duration, such as "41.1s" or "1m5.2s".
    h, m, s = re.fullmatch(r"(?:(\d+)h)?(?:(\d+)m)?([\d.]+)s", info["duration"]).groups()
    return int(h or 0) * 3600 + int(m or 0) * 60 + float(s)


def environment():
    buildinfo = output("go", "version", "-m", shutil.which("reel")) if shutil.which("go") else ""
    reel = re.search(r"^\s*mod\s+\S+\s+(\S+)", buildinfo, re.M)
    cpu = re.search(r"^model name\s*:\s*(.+)$", pathlib.Path("/proc/cpuinfo").read_text(), re.M)
    return {
        "date": time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime()),
        "vhs": output("vhs", "--version").strip(),
        "reel": reel[1] if reel else "unknown",
        "ffmpeg": output("ffmpeg", "-version").splitlines()[0],
        "hyperfine": output("hyperfine", "--version").strip(),
        "cpu": f"{cpu[1] if cpu else platform.machine()}, {os.cpu_count()} threads",
        "os": f"{platform.system()} {platform.release()}",
    }


def main():
    missing = [tool for tool in ("vhs", "reel", "ffmpeg", "hyperfine") if not shutil.which(tool)]
    if missing:
        sys.exit(f"not on PATH: {', '.join(missing)}")
    OUT.mkdir(parents=True, exist_ok=True)
    env = environment()
    print("\n".join(f"{k}: {v}" for k, v in env.items()))

    tapes = []
    with tempfile.TemporaryDirectory() as work:
        for name in TAPES:
            tape = DOCS / "tapes" / "bench" / f"{name}.tape"
            # The tape's first line is a comment that says what it does.
            about = tape.read_text().splitlines()[0].removeprefix("#").strip().rstrip(".")
            entry = {"name": name, "about": about, "length": tape_length(tape, work), "formats": {}}
            tapes.append(entry)
            for fmt in FORMATS:
                # VHS reads an absolute Output path as a regular expression,
                # and the tapes write files of their own, so each runs in a
                # scratch directory, with commands relative to it.
                cwd = pathlib.Path(work, f"{name}-{fmt}")
                cwd.mkdir()
                for tool in COMMANDS:
                    (cwd / f"{tool}.tape").write_text(f"Output {tool}.{fmt}\n{tape.read_text()}")
                result = OUT / f"{name}-{fmt}.json"
                hyperfine = ["hyperfine", "-N", "--warmup", "1", "--runs", RUNS, "--export-json", str(result)]
                for tool, cmd in COMMANDS.items():
                    hyperfine += ["-n", tool, " ".join(cmd)]
                subprocess.run(hyperfine, cwd=cwd, check=True)

                tools = entry["formats"][fmt] = {}
                for r in json.loads(result.read_text())["results"]:
                    tool, s = r["name"], r["summary"]
                    memory, processes = peak_memory(COMMANDS[tool], cwd)
                    tools[tool] = {
                        "wall": round(s["time_wall_clock"]["mean"], 3),
                        "wallStddev": round(s["time_wall_clock"]["stddev"], 3),
                        "cpu": round(s["time_cpu"]["mean"], 3),
                        "memoryMiB": round(memory),
                        "processes": processes,
                        "bytes": (cwd / f"{tool}.{fmt}").stat().st_size,
                    }

    (OUT / "bench-vhs.json").write_text(json.dumps({"env": env, "runs": int(RUNS), "tapes": tapes}, indent=2) + "\n")
    print()
    print("| tape | length | format | tool | wall | past the tape | cpu | memory | processes | size |")
    print("| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |")
    for t in tapes:
        for fmt, tools in t["formats"].items():
            for tool, r in tools.items():
                print(
                    f"| {t['name']} | {t['length']:.1f}s | {fmt} | {tool} | {r['wall']:.2f}s ± {r['wallStddev']:.2f} "
                    f"| {max(0, r['wall'] - t['length']):.2f}s | {r['cpu']:.2f}s | {r['memoryMiB']} MiB | {r['processes']} "
                    f"| {r['bytes'] // 1024} KiB |"
                )


if __name__ == "__main__":
    main()
