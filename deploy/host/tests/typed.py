"""typed.py COMMAND...: runs COMMAND on a pseudo-terminal and types answers.

Standard input holds one "PROMPT => ANSWER" a line: each answer is typed
once its prompt has appeared. Fails if a prompt doesn't come, if COMMAND
fails, or if it's still waiting for something when the answers run out.
"""
import os
import pty
import select
import sys
import time

WAIT = 30  # seconds for each prompt, and for the end


def main():
    steps = [line.rstrip("\n").split(" => ", 1) for line in sys.stdin if line.strip()]
    pid, fd = pty.fork()
    if pid == 0:
        os.execvp(sys.argv[1], sys.argv[1:])
    seen, deadline = "", time.time() + WAIT
    while True:
        if steps and steps[0][0] in seen:
            prompt, answer = steps.pop(0)
            seen = seen.split(prompt, 1)[1]
            time.sleep(0.05)  # a password prompt switches echo off first
            os.write(fd, answer.encode() + b"\n")
            deadline = time.time() + WAIT
            continue
        if time.time() > deadline:
            os.kill(pid, 9)
            sys.exit(f"\ntyped.py: gave up waiting for {steps[0][0] if steps else 'the end'!r}")
        if not select.select([fd], [], [], 0.5)[0]:
            continue
        try:
            data = os.read(fd, 65536)
        except OSError:  # the command ended
            break
        if not data:
            break
        sys.stdout.write(data.decode(errors="replace"))
        sys.stdout.flush()
        seen += data.decode(errors="replace")
    code = os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1])
    if steps:
        sys.exit(f"\ntyped.py: {steps[0][0]!r} was never asked")
    sys.exit(code)


main()
