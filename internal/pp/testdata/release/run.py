"""Run a release probe against a disposable pp on its own controlling TTY."""
import argparse
import os
import pty
import re
import select
import signal
import subprocess
import tempfile
from pathlib import Path

import sys
sys.dont_write_bytecode = True

from fixture import create

parser = argparse.ArgumentParser(description=__doc__)
parser.add_argument('probe', choices=['browser', 'dates', 'benchmark'])
parser.add_argument('--size', choices=[1, 100, 1000], type=int, default=1)
args = parser.parse_args()
base = Path(__file__).resolve().parent
with tempfile.TemporaryDirectory() as tmp:
    root = Path(tmp) / 'f'
    create(root, args.size)
    pid, fd = pty.fork()
    if not pid:
        os.environ.update(HOME=str(root / 'home'), PROJECTS=str(root / 'projects'))
        os.execl('bin/pp', 'pp')
    try:
        output = b''
        while not re.search(rb'http://127\.0\.0\.1:\d+\s', output):
            if not select.select([fd], [], [], 10)[0]:
                raise RuntimeError('no pp startup URL')
            output += os.read(fd, 1024)
        url = output.decode().strip()
        subprocess.run(['node', str(base / (args.probe + '.cjs')), url, str(root), str(pid)], check=True)
    finally:
        os.kill(pid, signal.SIGTERM)
        os.waitpid(pid, 0)
        os.close(fd)
