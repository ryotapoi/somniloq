#!/usr/bin/env python3
"""Collect upstream notices with go-licenses and preserve supplemental notices."""

import argparse
import json
import os
from pathlib import Path
import re
import stat
import subprocess
import tempfile


ROOT = Path(__file__).resolve().parents[1]
GO_LICENSES_VERSION = "v2.0.1"
TARGETS = (
    "darwin/amd64", "darwin/arm64", "linux/amd64", "linux/arm64",
    "windows/amd64", "windows/arm64",
)


def run(*args, **kwargs):
    return subprocess.check_output(args, cwd=ROOT, text=True, encoding="utf-8", **kwargs)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", help="fail if notices need updating")
    args = parser.parse_args()
    env = {**os.environ, "GOWORK": "off"}
    subprocess.run(["go", "mod", "download"], cwd=ROOT, check=True, env=env)
    requirements = json.loads(run("go", "mod", "edit", "-json", env=env))["Require"]
    modules = {}
    notices = {}
    source_notice_patterns = {
        "modernc.org/libc": r"\bcopyright(?:\s|\()|\blicen[cs]e\b",
        "modernc.org/sqlite": r"\bcopyright\s+(?:\([cC]\)|\d{4})|\bSPDX-License-Identifier:",
    }
    embedded = {name: {} for name in source_notice_patterns}

    for requirement in requirements:
        name = requirement["Path"]
        modules[name] = json.loads(run("go", "list", "-m", "-json", name, env=env))
        notices[name + "/LICENSE"] = (Path(modules[name]["Dir"]) / "LICENSE").read_text(encoding="utf-8")

    with tempfile.TemporaryDirectory(prefix="somniloq-notices-") as temporary:
        temporary_dir = Path(temporary).resolve()
        host_os, host_arch = run("go", "env", "GOHOSTOS", "GOHOSTARCH", env=env).splitlines()
        bin_dir = temporary_dir / "bin"
        subprocess.run(
            ["go", "install", f"github.com/google/go-licenses/v2@{GO_LICENSES_VERSION}"],
            cwd=ROOT, check=True,
            env={**env, "GOBIN": str(bin_dir), "GOOS": host_os, "GOARCH": host_arch},
        )
        go_licenses = bin_dir / ("go-licenses.exe" if host_os == "windows" else "go-licenses")
        scanned_source_paths = set()
        for target in TARGETS:
            goos, goarch = target.split("/")
            target_env = {**env, "GOOS": goos, "GOARCH": goarch, "CGO_ENABLED": "0"}
            destination = temporary_dir / goos / goarch
            subprocess.run(
                [str(go_licenses), "save", "./cmd/somniloq", "--ignore",
                 "github.com/ryotapoi/somniloq", "--save_path", str(destination)],
                cwd=ROOT, check=True, env=target_env,
            )
            for path in sorted(destination.rglob("*")):
                if path.is_file():
                    notices[path.relative_to(destination).as_posix()] = path.read_text(encoding="utf-8")
            # go-licenses does not detect notices embedded in generated Go code.
            sources = run(
                "go", "list", "-deps", "-f",
                '{{if .Module}}{{range .GoFiles}}{{$.Module.Path}}{{"\\t"}}{{$.Dir}}/{{.}}{{"\\n"}}{{end}}{{end}}',
                "./cmd/somniloq",
                env=target_env,
            )
            for source in sources.splitlines():
                name, _, filename = source.partition("\t")
                if name not in source_notice_patterns:
                    continue
                path = Path(filename)
                if path in scanned_source_paths:
                    continue
                scanned_source_paths.add(path)
                label = path.relative_to(modules[name]["Dir"]).as_posix()
                for match in re.finditer(
                    r"(?m)^[ \t]*(?://[^\n]*(?:\n[ \t]*//[^\n]*)*|/\*[\s\S]*?\*/)",
                    path.read_text(encoding="utf-8"),
                ):
                    comment = match.group().strip()
                    if re.search(source_notice_patterns[name], comment, re.IGNORECASE):
                        embedded[name].setdefault(comment, set()).add(label)

    supplements = {
        "modernc.org/sqlite": ("LICENSE-SQLITE",),
        "modernc.org/libc": ("LICENSE-3RD-PARTY.md",),
        "modernc.org/memory": ("LICENSE-MMAP-GO",),
    }
    for name, paths in supplements.items():
        for relative in paths:
            notices[name + "/" + relative] = (Path(modules[name]["Dir"]) / relative).read_text(encoding="utf-8")
    for name, comments in embedded.items():
        notices[name + "/embedded-source-notices"] = (
            "対象ビルドのソース内に保持された通知コメントです。\n"
            "生成ヘッダー由来の通知も含み、実行コードのライセンス分類を示すものではありません。\n\n"
            + "\n\n".join(
                "出典: " + ", ".join(sorted(paths)) + "\n\n" + comment
                for comment, paths in sorted(comments.items(), key=lambda item: sorted(item[1]))
            )
        )

    goroot = Path(run("go", "env", "GOROOT", env=env).strip())
    # Homebrew installs LICENSE beside libexec rather than inside GOROOT.
    go_license = goroot / "LICENSE"
    if not go_license.is_file():
        go_license = goroot.parent / "LICENSE"
    notices["Go/LICENSE"] = go_license.read_text(encoding="utf-8")
    notices["Go/PATENTS"] = (goroot / "PATENTS").read_text(encoding="utf-8")
    for path in sorted((goroot / "src/vendor").rglob("LICENSE")):
        notices["Go/" + path.relative_to(goroot).as_posix()] = path.read_text(encoding="utf-8")

    sections = [
        "THIRD-PARTY NOTICES\n\n"
        "somniloq が利用する外部ソフトウェアのライセンス・著作権通知です。\n"
        "go.mod の直接・間接依存と、各対象環境の CLI 依存を収集しています。\n"
        "実際に含まれるコードはビルド対象により異なります。\n"
        "ライセンス原文は以下に保持しています。\n\n"
        f"生成: scripts/update-third-party-notices.py (go-licenses {GO_LICENSES_VERSION})\n"
        "収集対象: " + ", ".join(TARGETS) + "\n"
        "Go: " + run("go", "env", "GOVERSION", env=env).strip() + "\n\n"
        "依存モジュール:\n" + "".join(
            name + " " + modules[name]["Version"] + "\n" for name in sorted(modules)
        )
    ]
    for name, content in sorted(notices.items()):
        sections.append("\n" + "=" * 72 + "\n" + name + "\n" + "=" * 72 + "\n\n" + content.rstrip() + "\n")
    output = "".join(sections)
    destination = ROOT / "THIRD-PARTY-NOTICES.txt"
    if args.check:
        if destination.read_text(encoding="utf-8") != output:
            raise SystemExit("THIRD-PARTY-NOTICES.txt is outdated; regenerate it.")
    else:
        temporary = tempfile.NamedTemporaryFile(
            mode="w", encoding="utf-8", dir=destination.parent,
            prefix=f".{destination.name}.", delete=False,
        )
        temporary_path = Path(temporary.name)
        try:
            with temporary:
                temporary.write(output)
            try:
                permissions = stat.S_IMODE(destination.stat().st_mode)
            except FileNotFoundError:
                creation_mask = os.umask(0o777)
                os.umask(creation_mask)
                permissions = 0o666 & ~creation_mask
            temporary_path.chmod(permissions)
            temporary_path.replace(destination)
        finally:
            temporary_path.unlink(missing_ok=True)


if __name__ == "__main__":
    main()
