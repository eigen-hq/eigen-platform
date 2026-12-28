"""What test/footprint.sh saw of the installation, and what the cell uses now.

    footprint.py <folder of footprint.sh> <seconds to watch> <audit log>    prints JSON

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
    pods, again = [], []
    for p in json.loads(read("pods"))["items"]:
        for c in p["status"].get("initContainerStatuses", []) + p["status"].get("containerStatuses", []):
            if c["restartCount"]:
                space, name = p["metadata"]["namespace"], p["metadata"]["name"]
                said = sh(f'k3s kubectl -n {space} logs {name} -c {c["name"]} --previous --tail=3 2>/dev/null').strip()
                again.append({"container": f'{space}/{name}/{c["name"]}', "times": c["restartCount"], "said": said[-900:]})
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
        "again": again,
    }


def containers():
    """The name of every running container's part of the cell, by its id."""
    names = {}
    for p in json.loads(sh("k3s kubectl get pods -A -o json"))["items"]:
        label = p["metadata"].get("labels", {})
        app = label.get("app.kubernetes.io/name") or label.get("cnpg.io/cluster") or label.get("batch.kubernetes.io/job-name") or p["metadata"]["name"]
        for c in p["status"].get("containerStatuses", []) + p["status"].get("initContainerStatuses", []):
            if c.get("containerID"):
                names[c["containerID"].split("//")[1]] = f'{p["metadata"]["namespace"]}/{app}/{c["name"]}'
    return names


def spent(names, services):
    """The CPU time of every part of the cell and of all of it together, by the
    kernel's own count for its control group: a program that came and went
    between two looks is in it (a probe's command, a check every minute)."""
    seen = defaultdict(float)
    root = "/sys/fs/cgroup"
    for top in ("system.slice", "kubepods.slice"):
        for folder, _, files in os.walk(os.path.join(root, top)):
            group = folder.removeprefix(root)
            of = part(group + "/", names)
            leaf = re.search(r"(\.scope|\.service)$", group) and "/" not in re.split(r"\.(?:scope|service)", group)[1]
            if "cpu.stat" not in files or not (leaf or folder == os.path.join(root, top)):
                continue
            try:
                used = int(open(os.path.join(folder, "cpu.stat")).read().split()[1]) / 1e6
            except OSError:
                continue
            if folder == os.path.join(root, top):
                seen[""] += used
            elif of and of.removeprefix("machine/") in services:
                seen[""] -= used
            elif of:
                seen[of] += used
    return seen


def processes(before):
    """Every program that came with the cell: its name, its control group, its
    memory by its share of what it maps (PSS), its CPU time, the bytes it
    wrote to the disk, and who started it."""
    found = {}
    for pid in set(filter(str.isdigit, os.listdir("/proc"))) - before:
        try:
            read = lambda name: open(f"/proc/{pid}/{name}").read()
            pss = int(re.search(r"^Pss:\s+(\d+)", read("smaps_rollup"), re.M).group(1))
            stat = read("stat").rsplit(")", 1)[1].split()
            name = os.path.basename(read("cmdline").split("\0")[0]) or read("comm").strip()
            found[pid] = (name, read("cgroup").strip().rsplit("::", 1)[-1], pss * 1024, int(stat[11]) + int(stat[12]),
                          int(re.search(r"^write_bytes: (\d+)", read("io"), re.M).group(1)), stat[1])
        except (OSError, AttributeError):
            pass
    return found


def part(group, names):
    """The part of the cell a control group belongs to, None for the machine's own."""
    container = re.search(r"([0-9a-f]{64})", group)
    if container:
        return names.get(container.group(1), "a pod that came or went")
    unit = re.search(r"/system\.slice/([^/]+\.service)", group)
    return "machine/" + unit.group(1) if unit else None


def asked():
    """What the cluster was asked since it started, by who watches or writes what."""
    seen = defaultdict(float)
    for line in sh("k3s kubectl get --raw /metrics").splitlines():
        if line.startswith("apiserver_request_total{"):
            label = dict(re.findall(r'(\w+)="([^"]*)"', line))
            seen[f'{label.get("verb")} {label.get("resource")}'] += float(line.rsplit(" ", 1)[1])
    return seen


def askers(log, start, end):
    """Who asked the cluster for what in that time, from its audit log: a read
    of one object with the object's name, everything else by kind."""
    seen = defaultdict(int)
    for line in open(log):
        try:
            e = json.loads(line)
        except ValueError:
            continue
        if not start <= when(e["stageTimestamp"]) < end or e["stage"] == "ResponseStarted":
            continue
        about, name = e.get("objectRef") or {}, ""
        if about.get("name") and e["verb"] in ("get", "update", "patch"):
            name = f' {about.get("namespace", "")}/{about["name"]}'
        who = e["user"]["username"].removeprefix("system:serviceaccount:")
        if who in ("system:admin", "system:apiserver", "system:kube-controller-manager"):
            who += " " + e.get("userAgent", "").split("/")[0]
        what = "/".join(filter(None, (about.get("resource"), about.get("subresource")))) or e["requestURI"].split("?")[0]
        seen[who, f'{e["verb"]} {what}{name}'] += 1
    rate = lambda n: round(n / (end - start) * 60, 1)
    total = defaultdict(int)
    for (who, _), n in seen.items():
        total[who] += n
    return {
        "who": {w: rate(n) for w, n in sorted(total.items(), key=lambda t: -t[1])[:40]},
        "what": [{"who": w, "what": t, "per_min": rate(n)} for (w, t), n in sorted(seen.items(), key=lambda s: -s[1])[:120]],
    }


def at_rest(folder, window, log):
    """What the cell uses while nobody does anything."""
    there = lambda name: set(open(os.path.join(folder, name)).read().split())
    machine, services = there("programs-before"), there("services-before")
    names, first, asked_before, start = containers(), processes(machine), asked(), time.time()
    cpu_before = spent(names, services)
    time.sleep(window)
    end = time.time()
    cpu_after = spent(names, services)
    asked_after, last = asked(), processes(machine)
    names |= containers()
    # What a program wrote counts for its parent once it ends, all of it since
    # it started: what it had written before the watch began is taken off again.
    ended = defaultdict(int)
    for pid, was in first.items():
        if pid not in last:
            ended[was[5]] += was[4]
    ticks, seconds = os.sysconf("SC_CLK_TCK"), end - start
    programs, parts = (defaultdict(lambda: [0, 0.0, 0.0, 0.0]) for _ in range(2))
    for pid, (name, group, memory, cpu, wrote, _) in last.items():
        of = part(group, names)
        if of is None or of.removeprefix("machine/") in services:
            continue
        # One that came since then did all its work since then.
        before = first.get(pid, (0, 0, 0, 0, 0, ""))
        for one in programs[re.sub(r"^(postgres: \S+).*", r"\1", name)], parts[of]:
            one[0] += 1
            one[1] += memory / MB
            one[2] += (cpu - before[3]) / ticks / seconds * 1000
            one[3] += max(wrote - before[4] - ended[pid], 0) / MB / seconds * 3600
    requests = {k: round((n - asked_before.get(k, 0)) / seconds * 60, 1) for k, n in asked_after.items()}
    rate = {of: round((cpu_after[of] - cpu_before.get(of, 0)) / (end - start) * 1000, 1) for of in cpu_after}
    listed = lambda kind, all: [{kind: n, "count": c, "mb": round(m), "cpu_m": round(u, 1), "written_mb_h": round(w)} for n, (c, m, u, w) in sorted(all.items(), key=lambda p: -p[1][1])]
    return {
        "memory_mb": round(sum(p[1] for p in parts.values())),
        "cpu_m": round(sum(p[2] for p in parts.values())),
        "cpu_all_m": round(rate.pop("", 0)),
        "requests_per_min": round(sum(requests.values())),
        "written_mb_h": round(sum(p[3] for p in parts.values())),
        "programs": listed("program", programs),
        "parts": listed("part", parts),
        "cpu_of_parts_m": dict(sorted(((of, m) for of, m in rate.items() if m >= 0.5), key=lambda r: -r[1])),
        "requests": dict(sorted(((k, n) for k, n in requests.items() if n >= 1), key=lambda r: -r[1])[:40]),
        "asked": askers(log, start, end),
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
          f'(images {disk["images_mb"]} MB compressed). At rest {rest["memory_mb"]} MB of memory, {rest["cpu_m"]} m of CPU ({rest["cpu_all_m"]} m with every program that came and went), {rest["requests_per_min"]} requests a minute, {rest["written_mb_h"]} MB written an hour.\n')
    row = lambda *cells: print("| " + " | ".join(str(c) for c in cells) + " |")
    for head, rows in (
        (("Step", "starts at s", "takes s"), [(s["step"], s["at"], s["s"]) for s in i["steps"]]),
        (("The log stood still after", "at s", "for s"), [(s["after"].replace("|", "/"), s["at"], s["s"]) for s in i["log"]]),
        (("Program at rest", "how many", "MB", "CPU m", "MB written an hour"), [(p["program"], p["count"], p["mb"], p["cpu_m"], p["written_mb_h"]) for p in rest["programs"]]),
        (("Part at rest", "programs", "MB", "CPU m", "MB written an hour"), [(p["part"], p["count"], p["mb"], p["cpu_m"], p["written_mb_h"]) for p in rest["parts"]]),
        (("Part at rest", "CPU m with what came and went"), rest["cpu_of_parts_m"].items()),
        (("Image", "MB", "pulled at s", "took", "waited", "for"), [(p["image"], p["mb"], p["at"], p["took"], p["waited"], p["for"]) for p in sorted(i["pulls"], key=lambda p: -p["mb"])]),
        (("Pod", "made at s", "placed", "started", "ready"), [(p["pod"], p["made"], p["placed"], p["started"], p["ready"]) for p in i["pods"]]),
        (("Ended and started again", "times", "its last words"), [(a["container"], a["times"], a["said"].replace("|", "/").replace("\n", "<br>")) for a in i["again"]]),
        (("Folder", "MB"), sorted(disk["folders_mb"].items(), key=lambda f: -f[1])),
        (("Request", "a minute"), rest["requests"].items()),
        (("Who asks the cluster", "a minute"), rest["asked"]["who"].items()),
        (("Who asks the cluster", "for what", "a minute"), [(a["who"], a["what"], a["per_min"]) for a in rest["asked"]["what"]]),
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
        json.dump({"installation": installation(sys.argv[1]), "at_rest": at_rest(sys.argv[1], float(sys.argv[2]), sys.argv[3]), "disk": on_disk()}, sys.stdout, indent=1)
