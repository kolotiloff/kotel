"""Darwin window lifecycle. No real clients or profiles in this fault injection."""
import os
import pathlib
import select
import shutil
import subprocess
import sys
import tempfile
import time

source = pathlib.Path(sys.argv[1]).resolve()
base = pathlib.Path.home() / "KotelTest"
base.mkdir(exist_ok=True, mode=0o700)


def ready(proc):
    assert select.select([proc.stdout], [], [], 8)[0], "no child"
    line = proc.stdout.readline().strip()
    assert line.isdecimal(), f"no bridge PID from guard (exit={proc.poll()})"
    return int(line)


def gone(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return True
    return False


with tempfile.TemporaryDirectory(dir=base, prefix="guard-") as folder:
    home = pathlib.Path(folder)
    guard = home / "Contents/MacOS/kotel-window-guard"
    bridge = home / "Contents/Resources/kotel"
    for path in (guard.parent, bridge.parent, home / "Library/Application Support/AgentMessenger"):
        path.mkdir(parents=True)
    shutil.copy(source, guard)
    bridge.write_text("""#!/usr/bin/env python3
import os, signal, sys, time
assert sys.argv[1:] == ['--root', 'mock', 'desktop']
if os.environ.get('WEDGE'):
    signal.signal(signal.SIGTERM, signal.SIG_IGN)
    print(os.getpid(), flush=True)
    time.sleep(25)
else:
    print(os.getpid(), flush=True)
    print(repr(sys.stdin.buffer.read(1)), flush=True)
""")
    bridge.chmod(0o700)
    args = [guard, "--root", "mock", "desktop"]
    opts = dict(stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
    env = dict(os.environ, HOME=folder)
    assert subprocess.run([guard, "serve"], env=env, timeout=3).returncode != 0
    with subprocess.Popen(args, env=dict(env, WEDGE="1"), **opts) as stuck:
        old = ready(stuck)
        with subprocess.Popen(args, env=env, **opts) as new:
            assert not select.select([new.stdout], [], [], .3)[0], "duplicate bridge"
            stuck.stdin.close()
            assert ready(new) != old and gone(old)
            assert stuck.wait(timeout=5) != 0
            assert new.communicate("Q", timeout=5)[0].strip() == "b'Q'"
            assert new.returncode == 0
    # Simulate an app crash. This test retains the writing end, so EOF
    # alone cannot release the bridge. Do not send the client Quit byte.
    launcher = "import subprocess,sys; p=subprocess.Popen(sys.argv[1:]); p.wait()"
    with subprocess.Popen([sys.executable, "-c", launcher, *args], env=env,
                          stderr=subprocess.PIPE, **opts) as owner:
        child = ready(owner)
        owner.kill()
        owner.wait(timeout=5)
        assert select.select([owner.stdout], [], [], 5)[0]
        assert owner.stdout.readline().strip() == "b''"
        for _ in range(100):
            if gone(child):
                break
            time.sleep(.05)
        assert gone(child), "orphaned bridge"
    print("Window guard: wedged child reaped, single replacement, explicit Quit, parent loss with pipe open")
