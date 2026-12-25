"""What test/footprint.sh saw of the installation, and what the cell uses now.

    footprint.py <folder of footprint.sh> <seconds to watch>    prints JSON

With --table <result.json> it prints that result as Markdown.
"""
import json
import os
import re
import subprocess
import sys
import time
from collections import defaultdict
from datetime import datetime

MB = 1e6


def sh(command):
    return subprocess.run(command, shell=True, capture_output=True, text=True, timeout=300).stdout


def when(stamp):
    return datetime.fromisoformat(stamp.replace("Z", "+00:00")).timestamp()


def installation(folder):
    """How long the installation took, step by step, and what it waited for."""
    read = lambda name: open(os.path.join(folder, name), newline="\n").read()
    start, end = float(read("started")), float(read("finished"))
    steps = []
    for line in read("output").splitlines():
        at, _, text = line.partition(" ")
        found = re.match(r"\s*(?:\x1b\[[0-9;]*m)*[-·]\s*(?:\x1b\[[0-9;]*m)*\s*(.+?)(?:\x1b\[[0-9;]*m)*$", text)
        if found:
            steps.append((float(at), found.group(1).strip()))
    took = [
        {"step": name, "at": round(at - start), "s": round((steps[i + 1][0] if i + 1 < len(steps) else end) - at)}
        for i, (at, name) in enumerate(steps)
    ]
    # Where the installer's log stood still.
    log = [(float(line.split(" ", 1)[0]), line.split(" ", 1)[1]) for line in read("log").split("\n") if " " in line]
    slow = [
        {"after": re.sub(r"\x1b\[[0-9;]*m", "", text).strip()[:120], "at": round(at - start), "s": round(log[i + 1][0] - at, 1)}
        for i, (at, text) in enumerate(log[:-1])
        if log[i + 1][0] - at >= 2
    ]
    pulls = {}
    for e in json.loads(read("events"))["items"]:
        if e.get("reason") != "Pulled":
            continue
        found = re.search(r'pulled image "([^"]+)" in (\S+) \((\S+) including waiting\)\. Image size: (\d+)', e.get("message", ""))
        if found:
            image = found.group(1)
            pulls[image] = {
                "image": image.split("@")[0],
                "mb": round(int(found.group(4)) / MB, 1),
                "took": found.group(2),
                "waited": found.group(3),
                "at": round(when(e.get("eventTime") or e["firstTimestamp"]) - start),
                "for": f'{e["involvedObject"]["namespace"]}/{e["involvedObject"]["name"]}',
            }
    pods = []
    for p in json.loads(read("pods"))["items"]:
        ready = {c["type"]: c for c in p["status"].get("conditions", [])}
        moment = lambda kind: round(when(ready[kind]["lastTransitionTime"]) - start) if ready.get(kind, {}).get("status") == "True" else None
        pods.append(
            {
                "pod": f'{p["metadata"]["namespace"]}/{p["metadata"]["name"]}',
                "made": round(when(p["metadata"]["creationTimestamp"]) - start),
                "placed": moment("PodScheduled"),
                "started": moment("PodReadyToStartContainers"),
                "ready": moment("Ready"),
            }
        )
    number = lambda name: int(read(name))
    return {
        "seconds": round(end - start),
        "steps": took,
        "log": slow,
        "disk_mb": round((number("disk-after") - number("disk-before")) * 1024 / MB),
        "received_mb": round((number("net-after") - number("net-before")) / MB),
        "pulls": sorted(pulls.values(), key=lambda p: p["at"]),
        "pods": sorted(pods, key=lambda p: p["made"]),
    }


def groups(before):
    """The control group of every running container, and of the services that came with the cell."""
    names = {}
    for p in json.loads(sh("k3s kubectl get pods -A -o json"))["items"]:
        for c in p["status"].get("containerStatuses", []) + p["status"].get("initContainerStatuses", []):
            if c.get("state", {}).get("running"):
                app = p["metadata"].get("labels", {}).get("app.kubernetes.io/name") or p["metadata"].get("labels", {}).get("cnpg.io/cluster") or p["metadata"]["name"]
                names[c["containerID"].split("//")[1]] = f'{p["metadata"]["namespace"]}/{app}/{c["name"]}'
    found = {}
    for folder, _, files in os.walk("/sys/fs/cgroup"):
        if "cpu.stat" not in files:
            continue
        container = re.search(r"([0-9a-f]{64})", os.path.basename(folder))
        if container and container.group(1) in names:
            found[folder] = names[container.group(1)]
        elif re.fullmatch(r"/sys/fs/cgroup/system\.slice/[^/]+\.service", folder) and os.path.basename(folder) not in before:
            found[folder] = "machine/" + os.path.basename(folder)
    return found


def usage(folder):
    """CPU time, and the memory only the programs in it can give back: no files the kernel keeps for speed."""
    stat = lambda name: dict(l.split()[:2] for l in open(os.path.join(folder, name)))
    memory = 0
    if os.path.exists(os.path.join(folder, "memory.stat")):
        kept = stat("memory.stat")
        memory = sum(int(kept.get(k, 0)) for k in ("anon", "shmem", "kernel_stack", "pagetables", "slab_unreclaimable"))
    return int(stat("cpu.stat")["usage_usec"]), memory


def processes(before):
    """Memory of every program by its share of what it maps (PSS), and its CPU time."""
    found = {}
    for pid in set(filter(str.isdigit, os.listdir("/proc"))) - before:
        try:
            pss = int(re.search(r"^Pss:\s+(\d+)", open(f"/proc/{pid}/smaps_rollup").read(), re.M).group(1))
            stat = open(f"/proc/{pid}/stat").read().rsplit(")", 1)[1].split()
            found[pid] = (open(f"/proc/{pid}/cmdline").read().split("\0")[0], pss * 1024, int(stat[11]) + int(stat[12]))
        except (OSError, AttributeError):
            pass
    return found


def asked():
    """What the cluster was asked since it started, by who watches or writes what."""
    seen = defaultdict(float)
    for line in sh("k3s kubectl get --raw /metrics").splitlines():
        if line.startswith("apiserver_request_total{"):
            label = dict(re.findall(r'(\w+)="([^"]*)"', line))
            seen[f'{label.get("verb")} {label.get("resource")}'] += float(line.rsplit(" ", 1)[1])
    return seen


def at_rest(folder, window):
    """What the cell uses while nobody does anything."""
    there = lambda name: set(open(os.path.join(folder, name)).read().split())
    machine = there("programs-before")
    where = groups(there("services-before"))
    before, first, asked_before, start = {f: usage(f) for f in where}, processes(machine), asked(), time.time()
    time.sleep(window)
    seconds = time.time() - start
    asked_after, last = asked(), processes(machine)
    parts = defaultdict(lambda: [0.0, 0.0])
    for folder, name in where.items():
        try:
            cpu, memory = usage(folder)
        except OSError:
            continue
        parts[name][0] += memory / MB
        parts[name][1] += (cpu - before[folder][0]) / seconds / 1000
    ticks = os.sysconf("SC_CLK_TCK")
    programs = defaultdict(lambda: [0, 0.0, 0.0])
    for pid, (name, memory, cpu) in last.items():
        p = programs[os.path.basename(name)]
        p[0] += 1
        p[1] += memory / MB
        p[2] += (cpu - first.get(pid, (0, 0, cpu))[2]) / ticks / seconds * 1000
    requests = {k: round((n - asked_before.get(k, 0)) / seconds * 60, 1) for k, n in asked_after.items()}
    return {
        "memory_mb": round(sum(p[1] for p in last.values()) / MB),
        "cpu_m": round(sum(p[2] - first.get(pid, p)[2] for pid, p in last.items()) / ticks / seconds * 1000),
        "requests_per_min": round(sum(requests.values())),
        "programs": [{"program": n, "count": c, "mb": round(m), "cpu_m": round(u, 1)} for n, (c, m, u) in sorted(programs.items(), key=lambda p: -p[1][1]) if m >= 1 or u >= 1],
        "parts": [{"part": n, "mb": round(m), "cpu_m": round(c, 1)} for n, (m, c) in sorted(parts.items(), key=lambda p: -p[1][0])],
        "requests": dict(sorted(((k, n) for k, n in requests.items() if n >= 1), key=lambda r: -r[1])[:40]),
    }


def on_disk():
    images = []
    for i in json.loads(sh("k3s crictl images -o json") or '{"images":[]}')["images"]:
        images.append({"image": (i.get("repoTags") or i.get("repoDigests") or ["?"])[0].split("@")[0], "mb": round(int(i["size"]) / MB, 1)})
    folders = ["/var/lib/rancher/k3s/agent/containerd", "/var/lib/rancher/k3s/data", "/var/lib/rancher/k3s/server/db", "/var/lib/longhorn", "/var/log"]
    return {
        "images_mb": round(sum(i["mb"] for i in images)),
        "images": sorted(images, key=lambda i: -i["mb"]),
        "folders_mb": {f: round(int(sh(f"du -sk {f} 2>/dev/null").split("\t")[0] or 0) * 1024 / MB) for f in folders if os.path.isdir(f)},
    }


def table(r):
    i, rest, disk = r["installation"], r["at_rest"], r["disk"]
    print(f'**Installed in {i["seconds"] // 60}:{i["seconds"] % 60:02d}**, {i["received_mb"]} MB received, {i["disk_mb"]} MB on the disk '
          f'(images {disk["images_mb"]} MB compressed). At rest {rest["memory_mb"]} MB of memory, {rest["cpu_m"]} m of CPU, {rest["requests_per_min"]} requests a minute.\n')
    row = lambda *cells: print("| " + " | ".join(str(c) for c in cells) + " |")
    for head, rows in (
        (("Step", "starts at s", "takes s"), [(s["step"], s["at"], s["s"]) for s in i["steps"]]),
        (("The log stood still after", "at s", "for s"), [(s["after"].replace("|", "/"), s["at"], s["s"]) for s in i["log"]]),
        (("Program at rest", "how many", "MB", "CPU m"), [(p["program"], p["count"], p["mb"], p["cpu_m"]) for p in rest["programs"]]),
        (("Part at rest", "MB", "CPU m"), [(p["part"], p["mb"], p["cpu_m"]) for p in rest["parts"][:60]]),
        (("Image", "MB", "pulled at s", "took", "waited", "for"), [(p["image"], p["mb"], p["at"], p["took"], p["waited"], p["for"]) for p in sorted(i["pulls"], key=lambda p: -p["mb"])]),
        (("Pod", "made at s", "placed", "started", "ready"), [(p["pod"], p["made"], p["placed"], p["started"], p["ready"]) for p in i["pods"]]),
        (("Folder", "MB"), sorted(disk["folders_mb"].items(), key=lambda f: -f[1])),
        (("Request", "a minute"), rest["requests"].items()),
    ):
        row(*head)
        row(*["---"] * len(head))
        for cells in rows:
            row(*cells)
        print()


if __name__ == "__main__":
    if sys.argv[1] == "--table":
        table(json.load(open(sys.argv[2])))
    else:
        json.dump({"installation": installation(sys.argv[1]), "at_rest": at_rest(sys.argv[1], float(sys.argv[2])), "disk": on_disk()}, sys.stdout, indent=1)
