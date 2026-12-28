"""Check user-visible names without breaking imports, storage or credits."""
from pathlib import Path
import re
import subprocess
import sys

errors = []
keys = re.compile(r"'zrouterx(?:_(?:auth|key|pending_add|pending_import|mask_email)|-(?:oauth|locale|accent|theme|nav-pinned|nav-accordions|nav-groups|analytics-period-)|\.oauth\.(?:pending|callback)\.v1|\.update\.skipped)'")
for path in Path('web/src').rglob('*'):
    if path.suffix not in {'.svelte', '.ts', '.js', '.json'} or '.test.' in path.name:
        continue
    for n, line in enumerate(path.read_text().splitlines(), 1):
        if line.strip().startswith(('//', '/*', '*', '<!--')):
            continue
        line = keys.sub('', line)
        if path.name == 'TopBar.svelte':
            line = line.replace('Support upstream ZRouterX', '').replace('local fork of ZRouterX', '')
        if path.name == 'providerShare.ts' and 'const IMPORT_SHARE_SCHEMES' in line:
            line = line.replace("'zrouterx://'", '')
        if path.name == 'ImportProviderModal.svelte':
            line = line.replace('.zeroroute,.zrouterx,', '')
        if 'zrouterx' in line.lower() or (path.name == 'CliToolsView.svelte' and '9router' in line.replace('has9Router', '').lower()):
            errors.append(f'{path}:{n}: legacy dashboard name')

for path in [Path('README.md'), Path('SECURITY.md'), Path('scripts/notify-telegram.sh'), Path('tools/sitegen/template.go'), Path('site/llms.txt'), *Path('wiki').glob('*.md'),
             *Path('skills').rglob('*.md'), *Path('.github/ISSUE_TEMPLATE').glob('*.yml')]:
    for n, line in enumerate(path.read_text().splitlines(), 1):
        if re.search(r'(?<![\w/])zrouterx(?:\s+(?:[a-z]|--)|-(?:linux|windows|darwin|tray)|$)|Not published yet|No ZeroRoute release has been published', line.replace('ln -s zrouterx zeroroute', '')):
            errors.append(f'{path}:{n}: outdated instructions')

release = Path('.github/workflows/release.yml').read_text()
for platform in ['linux-amd64', 'linux-arm64', 'darwin-amd64', 'darwin-arm64',
                 'windows-amd64.exe', 'tray-windows-amd64.exe']:
    for prefix in ['zeroroute-', 'zrouterx-']:
        if len(re.findall(r'^ +'+re.escape(prefix+platform)+r'$', release, re.M)) != 1:
            errors.append(f'Expected one release asset: {prefix}{platform}')

if len(sys.argv) == 2:
    for command in [[], ['update'], ['db', 'backup'], ['service']]:
        help_text = subprocess.check_output([sys.argv[1], *command, '--help'], text=True, timeout=15)
        if 'zeroroute' not in help_text.lower() or 'zrouterx' in help_text.lower():
            errors.append(f'CLI {command}: check help output')
if errors:
    sys.exit('\n'.join(errors))
print('ZeroRoute branding checks passed')
