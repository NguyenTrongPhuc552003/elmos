"""Row Q1 of docs/developer/ci-runner-retry-20261219.md."""
import importlib.util
import os
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location("runner_retry", os.path.join(HERE, "runner-retry.py"))
rr = importlib.util.module_from_spec(spec)
spec.loader.exec_module(rr)


def job(name, conclusion, steps=0):
    return {"name": name, "conclusion": conclusion,
            "steps": [{"name": f"step {i}", "conclusion": conclusion} for i in range(steps)]}


# the three runs of 2026-12-14 to 2026-12-18 (macos 50272273083, getting
# started 49834834142, first boot 49373826960), as the API listed them
MACOS = [job("rootfs image passes e2fsck (macOS)", "cancelled"),
         job("kernel patches apply and build (macOS)", "cancelled"),
         job("go / vet, test, build", "cancelled")]
GETTING_STARTED = [job("getting started (arm, macOS)", "success", 9),
                   job("getting started (riscv, macOS)", "success", 9),
                   job("getting started (arm64, macOS)", "cancelled")]
FIRST_BOOT = [job("first boot (macos-latest)", "cancelled"),
              job("first boot (windows-latest)", "success", 7),
              job("first boot (ubuntu-24.04)", "success", 7)]


class Decide(unittest.TestCase):
    def test_runner_misses_are_retried(self):
        for jobs in (MACOS, GETTING_STARTED, FIRST_BOOT):
            self.assertEqual(rr.decide(jobs, 1, "failure"), "retry")

    def test_a_real_failure_is_not(self):
        jobs = [job("go / vet, test, build", "failure", 6)]
        self.assertTrue(rr.decide(jobs, 1, "failure").startswith("no: started and failed"))

    def test_a_mix_is_not(self):
        jobs = MACOS[:2] + [job("go / vet, test, build", "failure", 6)]
        self.assertTrue(rr.decide(jobs, 1, "failure").startswith("no: started and failed"))

    def test_only_the_first_attempt(self):
        self.assertTrue(rr.decide(MACOS, 2, "failure").startswith("no: attempt 2"))

    def test_a_pass_is_left_alone(self):
        self.assertEqual(rr.decide([job("x", "success", 3)], 1, "success"), "no: the run passed")


if __name__ == "__main__":
    unittest.main()
