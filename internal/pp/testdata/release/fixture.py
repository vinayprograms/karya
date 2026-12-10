"""Create disposable projects and isolated Karya settings in a NEW directory."""
import argparse
from datetime import datetime, timedelta
from pathlib import Path


def create(root, size):
    root.mkdir()  # Never overwrite a user's project or configuration
    cfg = root / 'home/.config/karya/config.toml'
    cfg.parent.mkdir(parents=True)
    cfg.write_text('[todo]\nactive = ["TODO", "VERIFY"]\n')
    for project in ['Launch', 'Private']:
        count = size if project == 'Launch' else 1
        for i in range(count):
            stamp = datetime(2026, 1, 1) + timedelta(seconds=i)
            path = root / 'projects' / project / 'notes' / stamp.strftime('%Y%m%d%H%M%S') / 'README.md'
            path.parent.mkdir(parents=True)
            if project == 'Private':
                body = '# Private-only heading\n\nTODO: PRIVATE-CANARY\n'
            else:
                body = (f'# Launch {i}\n\nOwner-only prose.\n\nTODO: [group{i}] Review #team\n'
                        '  VERIFY: Duplicate @s:2026-01-31T09:00-10:00\n'
                        '  TODO: Duplicate @d:2026-02-02\n'
                        f'TODO: Ship ^group{i} @s:2026-01-31..2026-02-02 @d:2026-02-03..2026-02-05\n'
                        + ''.join(f'TODO: Follow up {j} @s:2026-02-01\n' for j in range(6)))
            path.write_bytes(body.replace('\n', '\r\n' if i % 2 == 0 else '\n').encode())


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('root', type=Path)
    parser.add_argument('--size', type=int, choices=[1, 100, 1000], default=1)
    args = parser.parse_args()
    create(args.root, args.size)
