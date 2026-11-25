"""Qualify shared mkdir locks using Windows/SMB and Linux/local paths.

Only synthetic inputs in an existing, provenanced test root are permitted.
No server, monitor, production endpoint or actual feedback is used.
"""
import argparse
import base64
import concurrent.futures
import hashlib
import json
import os
import shlex
from pathlib import Path
import subprocess
import time
import uuid


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--windows-exe", required=True)
    p.add_argument("--linux-exe", required=True)
    p.add_argument("--windows-root", required=True)
    p.add_argument("--linux-root", required=True)
    p.add_argument("--ssh-host", required=True)
    p.add_argument("--linux-python", default="python3")
    args = p.parse_args()
    root = Path(args.windows_root)
    assert (root / "WORKING-DIRECTORY.md").is_file(), "provenance required first"
    marker = json.loads((root / "ENVIRONMENT.json").read_text(encoding="utf-8-sig"))
    assert marker.get("environment") == "test"
    file = root / "shared.md"
    assert not file.exists(), "fresh synthetic fixture only"
    file.write_text("# Isolated test\n\n- [ ] Alice (2020-01-02 03:04:05): Root\n", encoding="utf-8")
    linux_file = args.linux_root + "/shared.md"
    env = os.environ.copy()
    env["APPDATA"] = str(root / "windows-config")
    env["LOCALAPPDATA"] = str(root / "windows-local")

    def remote(script):
        encoded = base64.b64encode(script.encode()).decode()
        return ["ssh", args.ssh_host, shlex.quote(args.linux_python) + " -c \"exec(__import__('base64').b64decode('" + encoded + "'))\""]

    def cli(windows, argv):
        if windows:
            return subprocess.run([args.windows_exe] + argv, capture_output=True, text=True, env=env, timeout=30)
        script = "import os,subprocess,sys\nos.environ['XDG_CONFIG_HOME']=" + repr(args.linux_root + "/linux-config") + "\n"
        script += "p=subprocess.run(" + repr([args.linux_exe] + argv) + ",capture_output=True,text=True)\nsys.stdout.write(p.stdout)\nsys.stderr.write(p.stderr)\nsys.exit(p.returncode)\n"
        return subprocess.run(remote(script), capture_output=True, text=True, timeout=30)

    def checked(result):
        assert result.returncode == 0, (result.returncode, result.stderr, result.stdout)
        return json.loads(result.stdout)

    stamp = "2020-01-02 03:04:05"
    token = uuid.uuid4().hex
    script = "import json,os,pathlib,time\n"
    script += "root=pathlib.Path(" + repr(args.linux_root) + ")\nlock=pathlib.Path(" + repr(linux_file + ".remark-write.lock") + ")\nlock.mkdir(mode=0o700)\n"
    script += "owner=lock/'owner-" + token + ".json'\n"
    script += "with owner.open('x') as f:\n json.dump({'version':1,'token':" + repr(token) + ",'host':'linux-fixture','pid':os.getpid(),'created_at':'synthetic'},f);f.flush();os.fsync(f.fileno())\n"
    script += "(root/'linux-held').touch()\ndeadline=time.monotonic()+20\nwhile not (root/'release-linux').exists():\n if time.monotonic()>deadline: raise RuntimeError('test release timeout')\n time.sleep(.025)\nowner.unlink();lock.rmdir()\n"
    holder = subprocess.Popen(remote(script), stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
    deadline = time.monotonic() + 10
    while not (root / "linux-held").exists():
        if holder.poll() is not None:
            _, stderr = holder.communicate()
            raise AssertionError("Linux lock holder failed: " + stderr)
        assert time.monotonic() < deadline, "Linux did not acquire fixture lock"
        time.sleep(.025)
    with concurrent.futures.ThreadPoolExecutor() as pool:
        waiting = pool.submit(cli, True, ["seen", str(file), stamp, "-as", "WindowsReader", "-json"])
        time.sleep(.3)
        assert not waiting.done(), "Windows writer bypassed Linux-owned directory lock"
        assert "WindowsReader" not in file.read_text(encoding="utf-8")
        (root / "release-linux").touch()
        checked(waiting.result())
    _, stderr = holder.communicate(timeout=10)
    assert holder.returncode == 0, stderr

    lock = Path(str(file) + ".remark-write.lock")
    lock.mkdir()
    token = uuid.uuid4().hex
    owner = lock / ("owner-" + token + ".json")
    with owner.open("x", encoding="utf-8") as f:
        json.dump({"version": 1, "token": token, "host": "windows-fixture", "pid": os.getpid(), "created_at": "synthetic"}, f)
        f.flush()
        os.fsync(f.fileno())
    with concurrent.futures.ThreadPoolExecutor() as pool:
        waiting = pool.submit(cli, False, ["seen", linux_file, stamp, "-as", "LinuxReader", "-json"])
        time.sleep(.3)
        assert not waiting.done(), "Linux writer bypassed Windows-owned directory lock"
        owner.unlink()
        lock.rmdir()
        checked(waiting.result())

    def reply(i):
        windows = i % 2 == 0
        target = str(file) if windows else linux_file
        return checked(cli(windows, ["reply", target, stamp, "-as", "Writer" + str(i), "-text", "message-" + str(i), "-again", "-json"]))

    with concurrent.futures.ThreadPoolExecutor(max_workers=12) as pool:
        receipts = list(pool.map(reply, range(12)))
    win = checked(cli(True, ["read", str(file), "-json"]))
    linux = checked(cli(False, ["read", linux_file, "-json"]))
    assert win == linux, "reader projections differ across shared-path clients"
    messages = win["threads"][0]["messages"]
    assert len(messages) == 13
    assert {m["body_md"] for m in messages[1:]} == {"message-" + str(i) for i in range(12)}
    assert len({r["time"] for r in receipts}) == 12
    assert "WindowsReader" in messages[0]["seen_by"] and "LinuxReader" in messages[0]["seen_by"]
    assert not lock.exists()
    result = {"passed": True, "environment": "test", "production_requests": 0,
              "windows_smb_linux_local_lock_both_directions": True,
              "concurrent_cross_platform_messages": 12, "preserved_messages": len(messages),
              "identical_reader_projection": True, "file_hash": win["file_hash"],
              "windows_exe_sha256": hashlib.sha256(Path(args.windows_exe).read_bytes()).hexdigest()}
    (root / "result.json").write_text(json.dumps(result, indent=2) + "\n", encoding="utf-8")
    print(json.dumps(result, indent=2))


if __name__ == "__main__":
    main()
