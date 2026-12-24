"""Runs the installer in a terminal as a person does and pastes the code of the
emergency sheet when it asks, for test/restore.sh.

  paste.py <file with the code> <command> [argument...]
"""
import os, pty, sys

with open(sys.argv[1]) as f:
    code = f.read().strip()
pid, terminal = pty.fork()
if pid == 0:
    os.environ.setdefault("TERM", "xterm")
    os.execvp(sys.argv[2], sys.argv[2:])
seen, asked = b"", 0
while True:
    try:
        out = os.read(terminal, 4096)
    except OSError:  # the terminal closes with the installer
        break
    if not out:
        break
    sys.stdout.buffer.write(out)
    sys.stdout.flush()
    seen = (seen + out)[-200:]
    if b"Code: " in seen:
        asked += 1
        if asked > 1:
            sys.exit("the installer did not take the code")
        seen = b""
        os.write(terminal, code.encode() + b"\n")
rc = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
if not asked:
    sys.exit("the installer never asked for the code")
sys.exit(rc)
