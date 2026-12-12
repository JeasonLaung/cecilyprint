"""Load production values verbatim, then replace this launcher with the Go process."""
import os
from pathlib import Path
import sys

from common import read_env


def main():
    root = Path(sys.argv[1])
    binary = str(root / 'current/server')
    environment = {**os.environ, **read_env(root / 'native.env')}
    # Values are already in the environment. Avoid a second dotenv parser
    # interpreting password backslashes, quotes or dollar signs differently.
    os.execve(binary, [binary, 'serve', '--env', '/dev/null'], environment)


if __name__ == '__main__':
    main()
