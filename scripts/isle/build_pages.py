"""Check both READMEs and assemble only allowlisted public web assets."""
import argparse
import hashlib
import re
import shutil
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urlsplit

ROOT = Path(__file__).resolve().parents[2]
SCREENSHOTS = ROOT / 'docs/public/showcase'
FILES = {
    'index.html': 'presentation/index.html',
    'site.css': 'presentation/site.css',
    'site.js': 'presentation/site.js',
    'coast.svg': 'frontend/product/coast.svg',
    'mark.svg': 'frontend/product/mark.svg',
    'isle-desk-tour.html': 'docs/public/isle-desk-tour.html',
    'notices.txt': 'frontend/product/OPEN-SOURCE-NOTICES.txt',
}
IMAGES = {
    'ask', 'chat', 'dark', 'excerpt', 'guest', 'guest-phone', 'keys', 'knowledge',
    'library', 'login', 'login-phone', 'native', 'operator-list', 'operator-phone', 'quick',
}
for slug in IMAGES:
    FILES['showcase/' + slug + '.png'] = 'docs/public/showcase/' + slug + '.png'


def require(value, message):
    if not value:
        raise ValueError(message)


def check_markdown(path):
    raw = path.read_text(encoding='utf-8')
    targets = re.findall(r'\]\(([^)\s]+)\)', raw) + re.findall(r'<img[^>]+src="([^"]+)"', raw)
    for link in targets:
        u = urlsplit(link)
        if u.scheme or u.netloc or not u.path:
            continue
        local = (path.parent / unquote(u.path)).resolve()
        require(local.is_relative_to(ROOT) and local.exists(), f'{path.name}: broken link {link}')
    if path.name in ('README.md', 'README.en.md') and path.parent == ROOT:
        images = {Path(t).stem for t in targets if t.startswith('docs/public/showcase/')}
        require(images == IMAGES, f'Gallery mismatch in {path.name}: {images ^ IMAGES}')
        require(raw.count('<details>') == raw.count('</details>'), 'Unbalanced details')
        require(raw.count('~~~') % 2 == 0, 'Unclosed code block')


class SiteLinks(HTMLParser):
    def handle_starttag(self, tag, attrs):
        properties = dict(attrs)
        for key in ('src', 'href'):
            item = properties.get(key)
            if not item:
                continue
            url = urlsplit(item)
            if url.scheme or url.netloc:
                require(tag == 'a' and url.scheme == 'https' and url.hostname == 'github.com',
                        f'Unexpected dependency: {item}')
            elif url.path:
                require(url.path.startswith('./') and url.path[2:] in FILES, f'Broken static reference {item}')


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument('--out', type=Path, help='A new empty directory; omitted to validate only.')
    args = parser.parse_args()
    for path in ('README.md', 'README.en.md', 'README_CN.md', 'docs/isle/verification.md',
                 'deploy/chatwoot/README.md', 'deploy/chatwoot/PORTAL.md', 'deploy/chatwoot/ACCEPTANCE-2.md'):
        check_markdown(ROOT / path)
    SiteLinks().feed((ROOT / 'presentation/index.html').read_text(encoding='utf-8'))
    js = (ROOT / 'presentation/site.js').read_text(encoding='utf-8')
    require('fetch(' not in js and 'XMLHttpRequest' not in js, 'The public demo must not send messages')
    gallery = js.split('const screens = [', 1)[1].split('let active', 1)[0]
    slides = re.findall(r"\[\s*'([a-z-]+)',", gallery)
    require(len(slides) == 8, 'Expected eight interactive gallery tabs')
    for slug in slides:
        require(slug in IMAGES, 'Unknown screenshot: ' + slug)
    if args.out:
        dest = args.out.resolve()
        require(not dest.exists() or (dest.is_dir() and not any(dest.iterdir())), 'Output must be empty')
        dest.mkdir(exist_ok=True, parents=True)
    for name, source in FILES.items():
        path = ROOT / source
        require(not path.is_symlink() and path.resolve().is_relative_to(ROOT), f'Unsafe asset: {path}')
        raw = path.read_bytes()
        require(raw and len(raw) < 4 * 1024 * 1024, f'Invalid asset size: {path}')
        if name.endswith('.png'):
            require(raw.startswith(b'\x89PNG\r\n\x1a\n'), f'Invalid screenshot: {path}')
        if args.out:
            target = dest / name
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, target)
            require(hashlib.sha256(raw).digest() == hashlib.sha256(target.read_bytes()).digest(), name)
    print(f'OK · 2 README galleries · {len(IMAGES)} screenshots · {len(FILES)} public assets')


if __name__ == '__main__':
    main()
