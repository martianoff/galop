"""Runs a script of the TypeScript harness with Bazel's hermetic Node.js.

Usage: node_run.py <node> [--file DEST=PATH]... [--package NAME=PATH]... --
<script> [<arg>]...

Paths are runfiles locations (rlocationpath). The script runs in a directory
of its own, laid out as the harness expects:

  --file DEST=PATH      copies a file to DEST in the directory, the
                        compiled lexers and parsers among them;
  --package NAME=PATH   copies the npm package whose package.json is PATH
                        to node_modules/NAME, where the script and the
                        compiled modules find it.

The directory gets a package.json that makes its .js files ES modules.
<script> is DEST of one of the files. In the script's arguments, a suffix
"rloc:PATH" becomes PATH's absolute path, a suffix "manifest:PATH" the path
of a file that lists the files of the corpus manifest PATH (see
//differential:corpus.bzl), one a line, and a prefix "dir:DEST" DEST's
absolute path in the directory: "samples:rloc:PATH" is passed as
"samples:" and PATH's absolute path.
"""

import os
import shutil
import subprocess
import sys
import tempfile

from python.runfiles import runfiles


def main(argv):
    r = runfiles.Create()
    node = r.Rlocation(argv[0])
    sep = argv.index("--")
    opts, rest = argv[1:sep], argv[sep + 1:]
    work = tempfile.mkdtemp(prefix="ts_", dir=os.environ.get("TEST_TMPDIR"))
    with open(os.path.join(work, "package.json"), "w", encoding="utf-8") as f:
        f.write('{"type": "module"}\n')
    for flag, spec in zip(opts[::2], opts[1::2]):
        dest, path = spec.split("=", 1)
        src = r.Rlocation(path)
        if flag == "--file":
            target = os.path.join(work, dest)
            os.makedirs(os.path.dirname(target), exist_ok=True)
            shutil.copyfile(src, target)
        elif flag == "--package":
            shutil.copytree(os.path.dirname(src), os.path.join(work, "node_modules", dest))
        else:
            sys.exit("node_run.py: unknown flag " + flag)

    listings = {}

    def listing(manifest):
        # A file of its own per manifest: a run may read several.
        if manifest in listings:
            return listings[manifest]
        path = os.path.join(work, "corpus%d.txt" % len(listings))
        listings[manifest] = path
        with open(r.Rlocation(manifest), encoding="utf-8") as m, open(path, "w", encoding="utf-8") as out:
            for line in m:
                if line.strip():
                    out.write(r.Rlocation(line.rstrip("\n").split("\t")[-1]) + "\n")
        return path

    def resolve(arg):
        if arg.startswith("dir:"):
            return os.path.join(work, arg[len("dir:"):])
        for marker, fn in (("rloc:", r.Rlocation), ("manifest:", listing)):
            i = arg.find(marker)
            if i >= 0:
                return arg[:i] + fn(arg[i + len(marker):])
        return arg

    script = os.path.join(work, rest[0])
    return subprocess.call([node, script] + [resolve(a) for a in rest[1:]], cwd=work)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
