"""Copies the code hylad runs into internal/buildinfo/hyladSource.

An embed pattern reaches only files of the package's own directory, and
the code is the module's, so package buildinfo embeds a copy of it. The
copy is the files as they are: the fingerprint of a build is of the code
it was made of.

The copy is no package of this module: go list names it ./hyladSource,
not ./..., and go vet and go test take the same list.
"""

import filecmp
import json
import os
import shutil
import subprocess
import sys

OUT = "internal/buildinfo"
DIR = "_hyladSource"


def main():
    root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    os.chdir(root)
    if not os.path.isfile("go.mod"):
        sys.exit("sync-buildinfo: not a module")

    out = subprocess.run(
        [
            "go", "list", "-e", "-deps",
            "-json=ImportPath,Dir,Module,GoFiles,CgoFiles,EmbedFiles",
            "./internal/daemon",
        ],
        check=True,
        capture_output=True,
    ).stdout.decode()

    dst_root = os.path.join(OUT, DIR)
    if os.path.islink(dst_root):
        sys.exit("sync-buildinfo: refusing to write through a symlink")
    expected = {}

    dec = json.JSONDecoder()
    i = 0
    while i < len(out):
        while i < len(out) and out[i] in " \n\t":
            i += 1
        if i >= len(out):
            break
        p, i = dec.raw_decode(out, i)
        if not (p.get("Module") or {}).get("Main"):
            continue
        rel = os.path.relpath(p["Dir"], root)
        files = (p.get("GoFiles") or []) + (p.get("CgoFiles") or [])
        files += p.get("EmbedFiles") or []
        for f in files:
            src = os.path.join(p["Dir"], f)
            if not os.path.isfile(src):
                continue
            dst = os.path.join(dst_root, rel, f)
            expected[dst] = src

    # Prune before copying so a file can become a directory and vice versa.
    for directory, dirs, files in os.walk(dst_root, topdown=False):
        for name in files:
            path = os.path.join(directory, name)
            if path not in expected or os.path.islink(path):
                os.remove(path)
        for name in dirs:
            path = os.path.join(directory, name)
            if os.path.islink(path):
                os.unlink(path)
            elif not os.listdir(path):
                os.rmdir(path)

    for dst, src in expected.items():
        if os.path.isfile(dst):
            if filecmp.cmp(src, dst, shallow=False):
                continue
            os.remove(dst)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        shutil.copyfile(src, dst)


if __name__ == "__main__":
    main()
