"""Prepare a pinned Motty source tree or package the Windows compact build."""
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tomllib
import urllib.request
import zipfile


def git(*args):
    return subprocess.check_output(["git", *args], text=True, encoding="utf-8").strip()


def check(value, pattern):
    if not re.fullmatch(pattern, value):
        raise SystemExit(f"Unexpected release metadata: {value!r}")
    return value


def latest():
    request = urllib.request.Request("https://api.github.com/repos/t8y2/motty/releases/latest")
    if os.getenv("GH_TOKEN"):
        request.add_header("Authorization", "Bearer " + os.environ["GH_TOKEN"])
    with urllib.request.urlopen(request, timeout=30) as response:
        release = json.load(response)
    if release["draft"] or release["prerelease"]:
        raise SystemExit("Expected a stable upstream release")
    pin = re.search(r"Built against vivaui/viva `([0-9a-f]{40})`", release["body"] or "")
    if not pin:
        raise SystemExit("Missing Viva commit in upstream release notes")
    return release["tag_name"], pin[1]


def prepare(verify):
    if verify:
        version, viva = os.environ["VERSION"], os.environ["VIVA"]
    else:
        version, viva = latest()
    check(version, r"v[0-9]+\.[0-9]+\.[0-9]+")
    check(viva, r"[0-9a-f]{40}")
    print(f"Motty {version}, Viva {viva}", flush=True)
    git("fetch", "--no-tags", "https://github.com/t8y2/motty.git", f"refs/tags/{version}")
    upstream = git("rev-parse", "FETCH_HEAD^{commit}")
    if verify and upstream != os.environ["UPSTREAM"]:
        raise SystemExit("The upstream tag moved during the build")
    # Only merge in a disposable checkout. A conflict must stop both jobs.
    subprocess.run([
        "git", "-c", "user.name=github-actions[bot]",
        "-c", "user.email=41898282+github-actions[bot]@users.noreply.github.com",
        "merge", "--no-commit", "--no-ff", upstream,
    ], check=True)
    # CI definitions are maintained separately in this fork. Never import new
    # workflows through an unattended merge or require a workflow-scoped PAT.
    git("restore", "--source=HEAD", "--staged", "--worktree", "--",
        ".github/workflows", ".github/scripts/compact_release.py")
    if "v" + tomllib.loads(Path("viva.toml").read_text(encoding="utf-8"))["app"]["version"] != version:
        raise SystemExit("The merged app version does not match the upstream release")
    for name in ("compact_hover.go", "compact_monitor.go", "compact_monitor_test.go"):
        git("ls-files", "--error-unmatch", f"internal/workbench/{name}")
    tree = git("write-tree")
    if verify:
        if tree != os.environ["EXPECTED_TREE"]:
            raise SystemExit("Source tree differs from the tested Windows build")
        return
    with open(os.environ["GITHUB_OUTPUT"], "a", encoding="utf-8") as output:
        print(f"version={version}\nupstream={upstream}\nviva={viva}\ntree={tree}", file=output)


def package():
    version = check(os.environ["VERSION"], r"v[0-9]+\.[0-9]+\.[0-9]+")
    dist = Path("../dist")
    dist.mkdir(exist_ok=True)
    archive = dist / f"Motty-{version}-Compact-Windows-x64.zip"
    exe = Path("../motty-compact.exe")
    with exe.open("rb") as f:
        if f.read(2) != b"MZ":
            raise SystemExit("Missing Windows executable")
    # Only ship the program, its runtime, notices and a fresh portable marker.
    with zipfile.ZipFile(archive, "w", compression=zipfile.ZIP_DEFLATED) as z:
        z.write(exe, exe.name)
        z.writestr("motty-data/README.txt", (
            f"Motty {version} 单行监控版 · Windows x64\r\n"
            "解压后运行 motty-compact.exe。更新时保留原有 motty-data，请勿共享此目录。\r\n"
            "普通 SSH 连接默认显示监控条和 SSH 延迟。悬停查看详情，点击仪表盘可切换当前会话的显示。\r\n"
            "在设置的连接页面可关闭“SSH 连接后默认显示监控条”。本地终端和 ADB 有独立开关。\r\n"
            "此版本未经官方签名。请从 lansepeach/motty 的 Releases 更新，官方安装包不含此修改。\r\n"
        ).encode("utf-8-sig"))
        for item in ("LICENSE.txt", "NOTICE.md", "x64/conpty.dll",
                     "x64/x64/OpenConsole.exe", "x64/arm64/OpenConsole.exe"):
            z.write("internal/localshell/conpty/" + item, "conpty/" + item)
        for item in ("LICENSE", "NOTICE", "THIRD_PARTY_NOTICES.md", "internal/rdpcore/LICENSE",
                     "internal/rdpcore/NOTICE.md", "internal/workbench/icons/NOTICE",
                     "internal/workbench/schemes/LICENSE"):
            z.write(item, "licenses/" + item)
    with zipfile.ZipFile(archive) as z:
        if z.testzip() is not None:
            raise SystemExit("Corrupt ZIP")
    with archive.open("rb") as f:
        digest = hashlib.file_digest(f, "sha256").hexdigest()
    archive.with_suffix(".zip.sha256").write_text(
        f"{digest}  {archive.name}\n", encoding="ascii", newline="\n")
    print(archive.name, digest)


if __name__ == "__main__":
    mode = sys.argv[1]
    if mode == "package":
        package()
    elif mode in ("prepare", "verify"):
        prepare(mode == "verify")
    else:
        raise SystemExit("Expected prepare, verify or package")
