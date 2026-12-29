"""The CI helper scripts of the A5 fixes (docs/developer/a5-elmos-20261229.md).

E5-2 kdal-dt-node.py, E5-5 check-sdk-paths.py, E5-7 absent.sh, E5-9
demo-modules-tar.py; E5-6 and E5-8 the checkouts and the token of the
release workflows. Run: python3 -m unittest -v scripts/ci/test_ci_scripts.py
Needs git, bash and Python 3 only: oras, gh, fdtput and dtc are stubs.
"""
import importlib.util
import json
import os
import re
import subprocess
import tempfile
import time
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(os.path.dirname(HERE))


def load(name, file):
    spec = importlib.util.spec_from_file_location(name, os.path.join(HERE, file))
    mod = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(mod)
    return mod


dtnode = load("kdal_dt_node", "kdal-dt-node.py")
sdkpaths = load("check_sdk_paths", "check-sdk-paths.py")
modtar = load("demo_modules_tar", "demo-modules-tar.py")

# KDAL's scripts/ci/qemu-test-device.json at the pin of 2026-12-29
DEVICE = {"schema": "kdal-qemu-test-device/1", "node": "kdal-gpio@9030000", "compatible": "kdal,device",
          "over": "pl061@9030000", "base": "0x9030000", "size": "0x1000", "spi": 7, "intid": 39, "flags": 4}


def read(path, mode="r"):
    with open(path, mode) as f:
        return f.read()


def stub(bindir, name, body):
    path = os.path.join(bindir, name)
    with open(path, "w") as f:
        f.write("#!/bin/sh\n" + body + "\n")
    os.chmod(path, 0o755)


class DeviceNode(unittest.TestCase):
    """E5-2: the test device file is checked; fdtput gets an argument list."""

    def test_kdal_file_accepted(self):
        node, compat, reg, irq = dtnode.fields(DEVICE)
        self.assertEqual((node, compat), ("kdal-gpio@9030000", "kdal,device"))
        self.assertEqual(reg, ["0", "9030000", "0", "1000"])
        self.assertEqual(irq, ["0", "7", "4"])

    def test_refused(self):
        bad = {
            "node": ['kdal$(touch "$RUNNER_TEMP/pwned")@9030000', "kdal`id`@9030000", "kdal gpio@9030000",
                     "kdal-gpio", "/kdal-gpio@9030000", "kdal-gpio@9030000\n", "kdal-gpio@9030001", 7],
            "compatible": ["kdal,device$(id)", "kdal device", "kdal;device", "", None],
            "base": ["9030000", "0x9030000 0", "$(id)", 0x9030000],
            "size": ["0x", "1000"],
            "spi": ["7", -1, 1 << 32, True, 7.0],
            "flags": ["4", None],
            "schema": ["kdal-qemu-test-device/2"],
        }
        for key, values in bad.items():
            for v in values:
                with self.subTest(key=key, value=v), self.assertRaises(ValueError):
                    dtnode.fields(dict(DEVICE, **{key: v}))

    def run_script(self, device):
        with tempfile.TemporaryDirectory() as d:
            bindir = os.path.join(d, "bin")
            os.mkdir(bindir)
            log = os.path.join(d, "argv.log")
            # fdtput and dtc stubs: one line per call, each argument quoted
            stub(bindir, "fdtput", f'for a in "$@"; do printf "[%s]" "$a"; done >> "{log}"; echo >> "{log}"')
            stub(bindir, "dtc", 'echo "\tkdal-gpio@9030000 {"; echo "\t};"')
            with open(os.path.join(d, "dev.json"), "w") as f:
                json.dump(device, f)
            env = dict(os.environ, PATH=bindir + os.pathsep + os.environ["PATH"], RUNNER_TEMP=d)
            p = subprocess.run(["python3", os.path.join(HERE, "kdal-dt-node.py"), os.path.join(d, "dev.json"),
                                os.path.join(d, "x.dtb")], env=env, capture_output=True, text=True, check=False)
            calls = read(log).splitlines() if os.path.exists(log) else []
            calls = [c.replace(os.path.join(d, "x.dtb"), "DTB") for c in calls]
            return p, calls, os.path.exists(os.path.join(d, "pwned"))

    def test_script_calls_fdtput_with_arguments(self):
        p, calls, _ = self.run_script(DEVICE)
        self.assertEqual(p.returncode, 0, p.stderr)
        self.assertEqual(calls, [
            "[-c][DTB][/kdal-gpio@9030000]",
            "[-t][s][DTB][/kdal-gpio@9030000][compatible][kdal,device]",
            "[-t][x][DTB][/kdal-gpio@9030000][reg][0][9030000][0][1000]",
            "[-t][x][DTB][/kdal-gpio@9030000][interrupts][0][7][4]",
        ])

    def test_script_refuses_command_in_node(self):
        p, calls, pwned = self.run_script(dict(DEVICE, node='kdal$(touch "$RUNNER_TEMP/pwned")@9030000'))
        self.assertEqual(p.returncode, 1)
        self.assertIn("FAIL", p.stderr)
        self.assertEqual(calls, [], "fdtput ran for a refused file")
        self.assertFalse(pwned)


class SdkPaths(unittest.TestCase):
    """E5-5: sdk.yml's paths filters cover every input of sdk/rootfs."""

    def test_this_tree(self):
        self.assertEqual(sdkpaths.missing(ROOT), [])

    def test_inputs_include_the_imported_packages(self):
        got = sdkpaths.inputs(ROOT)
        for want in ("go.mod", "go.sum", "assets/embed.go", "assets/templates/init/init.sh.tmpl"):
            self.assertIn(want, got)
        dirs = {os.path.dirname(f) for f in got}
        for want in ("core/config", "core/context", "core/domain/rootfs", "core/infra/executor",
                     "third_party/ext4/compactext4", "sdk/rootfs"):
            self.assertIn(want, dirs)

    def test_old_lists_fail(self):
        old = ('on:\n  push:\n    branches: [main]\n    paths:\n      - "sdk/**"\n'
               '      - ".github/workflows/sdk.yml"\n      - "core/domain/rootfs/**"\n'
               '      - "third_party/ext4/**"\n  pull_request:\n    paths:\n      - "sdk/**"\n'
               '      - "core/domain/rootfs/**"\n      - "third_party/ext4/**"\n\npermissions:\n')
        lists = sdkpaths.filters(old)
        self.assertEqual(set(lists), {"push", "pull_request"})
        self.assertEqual(lists["pull_request"], ["sdk/**", "core/domain/rootfs/**", "third_party/ext4/**"])
        self.assertTrue(sdkpaths.missing(ROOT, old))

    def test_matches(self):
        self.assertTrue(sdkpaths.matches("core/infra/**", "core/infra/executor/shell.go"))
        self.assertFalse(sdkpaths.matches("core/infra/**", "core/infrastructure/x.go"))
        self.assertTrue(sdkpaths.matches("go.mod", "go.mod"))
        self.assertFalse(sdkpaths.matches("go.mod", "x/go.mod"))


class Absent(unittest.TestCase):
    """E5-7: an error while asking is not "absent"."""

    def absent(self, *args, path=None):
        env = dict(os.environ)
        if path:
            env["PATH"] = path + os.pathsep + env["PATH"]
        return subprocess.run(["bash", os.path.join(HERE, "absent.sh"), *args], env=env,
                              capture_output=True, text=True, check=False).returncode

    def test_git_tag(self):
        with tempfile.TemporaryDirectory() as d:
            repo = os.path.join(d, "r.git")
            git = ["git", "-c", "init.defaultBranch=main", "-c", "user.name=ci", "-c", "user.email=ci@invalid"]
            subprocess.run(git + ["init", "-q", repo], check=True)
            subprocess.run(git + ["-C", repo, "commit", "-q", "--allow-empty", "-m", "x"], check=True)
            subprocess.run(git + ["-C", repo, "tag", "v1.0.0"], check=True)
            self.assertEqual(self.absent("tag", repo, "refs/tags/v1.0.0"), 1)
            self.assertEqual(self.absent("tag", repo, "refs/tags/v9.9.9"), 0)
            # no such repository: git ls-remote exits 128, which an `if` took for "no tag"
            self.assertEqual(self.absent("tag", os.path.join(d, "nothing.git"), "refs/tags/v9.9.9"), 2)

    def test_oci(self):
        cases = [("exit 0", 1),
                 ('echo "Error: ghcr.io/o/p:t: not found" >&2; exit 1', 0),
                 ('echo "Error: failed to resolve: MANIFEST_UNKNOWN: manifest unknown" >&2; exit 1', 0),
                 ('echo "Error: response status code 401: unauthorized" >&2; exit 1', 2),
                 ('echo "Error: dial tcp: lookup ghcr.io: no such host" >&2; exit 1', 2),
                 ('echo "Error: response status code 503: service unavailable" >&2; exit 1', 2)]
        for body, want in cases:
            with self.subTest(body=body), tempfile.TemporaryDirectory() as d:
                stub(d, "oras", body)
                self.assertEqual(self.absent("oci", "ghcr.io/o/p:t", path=d), want)

    def test_release(self):
        cases = [('printf "v1.0.0\\nv3.3.0\\n"', "v3.3.0", 1),
                 ('printf "v1.0.0\\nv3.3.0\\n"', "v3.3", 0),
                 ('printf ""', "v3.3.0", 0),
                 ('echo "HTTP 502" >&2; exit 1', "v3.3.0", 2)]
        for body, tag, want in cases:
            with self.subTest(body=body, tag=tag), tempfile.TemporaryDirectory() as d:
                stub(d, "gh", body)
                self.assertEqual(self.absent("release", "o/r", tag, path=d), want)


class ModulesTar(unittest.TestCase):
    """E5-9: modules.tar.gz is the same bytes for the same files."""

    def test_reproducible(self):
        with tempfile.TemporaryDirectory() as d:
            src = os.path.join(d, "mod")
            os.makedirs(os.path.join(src, "kdal"))
            with open(os.path.join(src, "guesync.sh"), "w") as f:
                f.write("#!/bin/sh\necho guesync\n")
            with open(os.path.join(src, "kdal", "kdal.ko"), "wb") as f:
                f.write(os.urandom(4096))
            out = [os.path.join(d, n, "modules.tar.gz") for n in ("1", "2")]
            for i, o in enumerate(out):
                os.mkdir(os.path.dirname(o))
                if i:
                    t = time.time() + 7
                    os.utime(os.path.join(src, "kdal", "kdal.ko"), (t, t))
                    time.sleep(1.1)  # gzip's header time has one-second steps
                modtar.write(src, o)
            a, b = (read(o, "rb") for o in out)
            self.assertEqual(a, b)
            self.assertEqual(a[:2], b"\x1f\x8b")
            self.assertEqual(a[3] & 0x08, 0, "the gzip header names a file")
            self.assertEqual(a[4:8], b"\0\0\0\0", "the gzip header has a time")


def indent(line):
    return len(line) - len(line.lstrip())


def steps(text):
    """(first line, text) of each step of a workflow: the "- " items of
    each steps: list."""
    lines, out = text.splitlines(), []
    for i, line in enumerate(lines):
        if not re.match(r"^\s+steps:\s*$", line):
            continue
        top, item = indent(line), None
        for x in lines[i + 1:]:
            if x.strip() and indent(x) <= top:
                break
            if x.strip().startswith("- ") and (item is None or indent(x) == item):
                item = indent(x)
                out.append([x.strip(), x])
            elif out and item is not None:
                out[-1][1] += "\n" + x
    return [tuple(s) for s in out]


class ReleaseWorkflows(unittest.TestCase):
    """E5-6, E5-8: in the workflows that hold a write or package token,
    every checkout is pinned by commit and keeps no credentials, and
    release.yml gives GH_TOKEN only to the steps that call gh."""

    FILES = ("demo-release.yml", "release.yml", "sdk.yml")

    def test_checkouts(self):
        for name in self.FILES:
            text = read(os.path.join(ROOT, ".github", "workflows", name))
            found = [b for _, b in steps(text) if "uses: actions/checkout@" in b]
            self.assertTrue(found, name)
            for b in found:
                with self.subTest(file=name, step=b.splitlines()[0]):
                    self.assertRegex(b, r"uses: actions/checkout@[0-9a-f]{40} # v\d")
                    self.assertRegex(b, r"\n\s+persist-credentials: false")

    def test_release_token(self):
        text = read(os.path.join(ROOT, ".github", "workflows", "release.yml"))
        job = text[text.index("\n  build:"):text.index("\n  smoke:")]
        head = job[:job.index("\n    steps:")]
        self.assertNotIn("GH_TOKEN", head, "GH_TOKEN at the job level")
        with_token = [first for first, b in steps(job) if "GH_TOKEN:" in b]
        self.assertEqual(with_token, ["- name: The version is new and has a changelog section",
                                      "- name: Draft release"])

    def test_steps_parser(self):
        old = ("jobs:\n  build:\n    env:\n      GH_TOKEN: x\n    steps:\n"
               "      - uses: actions/checkout@v7\n      - name: a\n        run: |\n          echo\n")
        got = steps(old)
        self.assertEqual([f for f, _ in got], ["- uses: actions/checkout@v7", "- name: a"])
        self.assertNotRegex(got[0][1], r"persist-credentials: false")


if __name__ == "__main__":
    unittest.main()
