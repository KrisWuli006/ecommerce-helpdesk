"""Build a self-contained bilingual tour from a strict public asset allowlist."""

import argparse
import ast
import base64
import hashlib
import io
import json
import posixpath
import re
import shutil
import zipfile
from html import escape, unescape
from html.parser import HTMLParser
from pathlib import Path
from urllib.parse import unquote, urljoin, urlsplit
from xml.etree import ElementTree as ET

ROOT = Path(__file__).resolve().parents[2]
SITE = "https://kriswuli006.github.io/ecommerce-helpdesk/"
REPO = "https://github.com/KrisWuli006/ecommerce-helpdesk"
LANGS = {"zh-CN": "", "en": "en/"}
TOPICS = {
    "": "home",
    "amazon-seller-support/": "amazon",
    "case-memory/": "memory",
    "support-operations/": "operations",
    "amazon-seller-authorization/": "consent",
}
PAGES = {
    prefix + slug: (slug, lang) for lang, prefix in LANGS.items() for slug in TOPICS
}
DEMO = "isle-desk-demo.zip"
TOUR = "isle-desk-tour.html"
FILES = {
    "site.css": "presentation/site.css",
    "site.js": "presentation/site.js",
    "guide.css": "presentation/guide.css",
    "guide.js": "presentation/guide.js",
    "consent.js": "presentation/consent.js",
    "operations.css": "presentation/operations.css",
    "operations.js": "presentation/operations.js",
    "coast.svg": "frontend/product/coast.svg",
    "mark.svg": "frontend/product/mark.svg",
    "notices.txt": "frontend/product/OPEN-SOURCE-NOTICES.txt",
}
IMAGES = {
    "ask",
    "chat",
    "dark",
    "excerpt",
    "guest",
    "guest-phone",
    "keys",
    "knowledge",
    "library",
    "login",
    "login-phone",
    "native",
    "operator-list",
    "operator-phone",
    "quick",
    "amazon-queue",
    "store-workload",
    "case-playbook",
    "draft-review",
    "amazon-access",
    "amazon-order",
    "case-process",
    "case-assets",
    "case-recall",
}
for image in IMAGES:
    FILES[f"showcase/{image}.png"] = f"docs/public/showcase/{image}.png"

META = {
    "home": {
        "zh-CN": (
            "开源电商客服系统：多店铺收件箱与知识库 | 澄屿 Isle Desk",
            "自托管电商客服工作台，集中处理网站咨询和亚马逊买家邮件。体验分店知识检索、原文核对、客服交接记忆和人工回复。",
        ),
        "en": (
            "Open-Source Ecommerce Helpdesk & Shared Inbox | Isle Desk",
            "Self-host a shared inbox for website chat and Amazon buyer emails. Try store-scoped knowledge retrieval, verified citations and agent handoffs.",
        ),
        "image": "knowledge",
    },
    "amazon": {
        "zh-CN": (
            "亚马逊多店铺客服：买家邮件、站点分流与订单核对 | 澄屿",
            "用美国站和英国站示例体验亚马逊多店铺客服：统一邮件队列、独立卖家授权、SP-API 只读查单和人工草稿。附部署与接入步骤。",
        ),
        "en": (
            "Amazon Seller Helpdesk for Multiple Stores | Isle Desk",
            "Try a shared inbox for Amazon buyer emails across US and UK stores. Learn how email routing, SP-API order checks and human-reviewed drafts fit together.",
        ),
        "image": "amazon-queue",
    },
    "consent": {
        "zh-CN": (
            "亚马逊卖家授权与客服委托：SP-API OAuth 登录 | 澄屿",
            "体验亚马逊店铺授权、核验站点、分配客服和撤销访问。商家本人在 Amazon 登录，无需向坐席提供密码。附授权配置和邮箱接入说明。",
        ),
        "en": (
            "Amazon Seller Authorization & Agent Permissions | Isle Desk",
            "Try a simulated SP-API grant, verify a store, assign agents and pause access. Learn why Amazon consent, mailbox routing and reply permissions are separate.",
        ),
        "image": "amazon-access",
    },
    "operations": {
        "zh-CN": (
            "多店客服运营台：工单优先级、组合视图与交接清单 | 澄屿",
            "体验亚马逊客服如何跨店排序，筛选即将逾期的退换货咨询，保存工作视图，预览并确认交接待办。示例不使用真实买家数据。",
        ),
        "en": (
            "Ecommerce Helpdesk Triage, Team Views & Playbooks | Isle Desk",
            "Try a multi-store service queue. Prioritize Amazon returns, save a filtered view and apply a handoff checklist without losing completed work.",
        ),
        "image": "amazon-queue",
    },
    "memory": {
        "zh-CN": (
            "AI 客服记忆与换班交接：双图恢复待办和政策原文 | 澄屿",
            "用一笔换货演示客服双图记忆。切换处理图与资产图，勾选待办，模拟政策改版和新来信，查看 RAG 如何按本店权限恢复依据。",
        ),
        "en": (
            "Customer Support Memory for Agent Handoffs | Isle Desk",
            "Explore a case graph for support teams. Restore pending checks, trace policy sources and see how new buyer messages or policy changes affect retrieval.",
        ),
        "image": "case-process",
    },
}


def require(value, message):
    if not value:
        raise ValueError(message)


def check_markdown(path):
    raw = path.read_text(encoding="utf-8")
    targets = re.findall(r"\]\(([^)\s]+)\)", raw) + re.findall(
        r'<img[^>]+src="([^"]+)"', raw
    )
    for link in targets:
        u = urlsplit(link)
        if u.scheme or u.netloc or not u.path:
            continue
        local = (path.parent / unquote(u.path)).resolve()
        require(
            local.is_relative_to(ROOT) and local.exists(),
            f"{path.name}: broken link {link}",
        )
    if path.name in ("README.md", "README.en.md") and path.parent == ROOT:
        images = {
            Path(t).stem for t in targets if t.startswith("docs/public/showcase/")
        }
        require(images == IMAGES, f"Gallery mismatch in {path.name}: {images ^ IMAGES}")
        require(raw.count("<details>") == raw.count("</details>"), "Unbalanced details")
        require(raw.count("~~~") % 2 == 0, "Unclosed code block")


def relative(origin, target):
    result = posixpath.relpath(target or ".", origin or ".")
    return result + "/" if not target or target.endswith("/") else result


def metadata(slug, lang):
    spec = META[TOPICS[slug]]
    title, description = spec[lang]
    url = SITE + LANGS[lang] + slug
    image = SITE + "showcase/" + spec["image"] + ".png"
    lines = [f"<title>{escape(title)}</title>", f'<link rel="canonical" href="{url}">']
    for loc, prefix in {**LANGS, "x-default": ""}.items():
        lines.append(
            f'<link rel="alternate" hreflang="{loc}" href="{SITE + prefix + slug}">'
        )
    tags = {
        "description": description,
        "og:title": title,
        "og:description": description,
        "og:url": url,
        "og:image": image,
        "og:site_name": "Isle Desk",
        "og:type": "article" if slug else "website",
        "og:locale": "en_US" if lang == "en" else "zh_CN",
        "twitter:card": "summary_large_image",
        "twitter:title": title,
        "twitter:description": description,
        "twitter:image": image,
    }
    for key, value in tags.items():
        attr = "property" if key.startswith("og:") else "name"
        lines.append(f'<meta {attr}="{key}" content="{escape(value, quote=True)}">')
    schema = {
        "@context": "https://schema.org",
        "@type": "TechArticle" if slug else "SoftwareApplication",
        "name": title if slug else "Isle Desk",
        "description": description,
        "url": url,
        "image": image,
        "inLanguage": lang,
        "license": REPO + "/blob/main/LICENSE",
        "author": {
            "@type": "Person",
            "name": "kris",
            "url": "https://github.com/KrisWuli006",
        },
    }
    if slug:
        schema.update(
            headline=title,
            mainEntityOfPage=url,
            about={
                "@type": "SoftwareApplication",
                "name": "Isle Desk",
                "url": SITE + LANGS[lang],
            },
        )
    else:
        schema.update(
            applicationCategory="BusinessApplication",
            operatingSystem="Linux, macOS",
            softwareVersion=json.loads(
                (ROOT / "frontend/product/identity.json").read_text()
            )["edition"],
            isAccessibleForFree=True,
            downloadUrl=REPO,
            screenshot=image,
        )
    lines.append(
        '<script type="application/ld+json">'
        + json.dumps(schema, ensure_ascii=False)
        + "</script>"
    )
    return "\n  ".join(lines)


def render(path, slug, lang):
    template = {
        "home": "index.html",
        "operations": "operations.html",
        "consent": "consent.html",
    }.get(TOPICS[slug], "guide.html")
    raw = (ROOT / "presentation" / template).read_text(encoding="utf-8")
    for topic in ("AMAZON", "MEMORY"):
        block = rf"<!-- {topic} -->(.*?)<!-- /{topic} -->"
        raw = re.sub(
            block, r"\1" if TOPICS[slug].upper() == topic else "", raw, flags=re.DOTALL
        )
    raw = raw.replace("<!-- METADATA -->", metadata(slug, lang))
    # Only leaf text is localized. Pages are complete even without scripting.
    leaf = r'<([a-z][a-z0-9]*)([^<>]*?) data-en="([^"]*)"([^<>]*)>(.*?)</\1>'

    def translate(match):
        tag, start, en, end, zh = match.groups()
        value = escape(unescape(en), quote=False) if lang == "en" else zh
        return f"<{tag}{start}{end}>{value}</{tag}>"

    raw = re.sub(leaf, translate, raw, flags=re.DOTALL)
    require("data-en=" not in raw, f"Untranslated fragment: {path}")
    if lang == "en":
        raw = raw.replace('<html lang="zh-CN">', '<html lang="en">')
        for original, translation in {
            "点击「插入答复」，再按需要修改措辞。": "Insert the suggested reply, then edit it in your own words.",
            "Isle Desk · 客服会话与店铺知识原文": "Store inbox with verified knowledge sources",
            "客服双图记忆": "Case memory graph",
            "跨店客服队列": "Multi-store email queue",
            "换货问题的处理图与待办": "Exchange handoff and pending checks",
            "客服网站": "Visitor portal",
            "店铺授权与客服委托": "Seller authorization and agent access",
            "/README-Amazon.zh-CN.md": "/README-Amazon.md",
            "/README-Seller-Access.zh-CN.md": "/README-Seller-Access.md",
        }.items():
            raw = raw.replace(original, translation)

    def rewrite(match):
        key, dest = match.groups()
        local, _, fragment = dest.partition("#")
        if local in TOPICS:
            resource = LANGS[lang] + local
        else:
            resource = local
        suffix = "#" + fragment if fragment else ""
        current = (
            ' aria-current="page"' if local == slug and slug and key == "href" else ""
        )
        return f'{key}="{relative(path, resource)}{suffix}"{current}'

    raw = re.sub(r'(href|src)="\./([^"]*)"', rewrite, raw)
    other = "zh-CN" if lang == "en" else "en"
    target = relative(path, LANGS[other] + slug)
    label, short = ("简体中文", "中文") if lang == "en" else ("English", "EN")
    raw = re.sub(
        r'<a id="lang"[^>]*>[^<]*</a>',
        f'<a id="lang" href="{target}" hreflang="{other}" lang="{other}" aria-label="{label}">{short}</a>',
        raw,
    )
    return raw


class Links(HTMLParser):
    def __init__(self):
        super().__init__()
        self.items = []
        self.ids = set()
        self.headings = 0

    def handle_starttag(self, tag, attrs):
        props = dict(attrs)
        if props.get("id"):
            require(props["id"] not in self.ids, "Repeated id: " + props["id"])
            self.ids.add(props["id"])
        self.headings += tag == "h1"
        for key in ("src", "href"):
            if props.get(key):
                self.items.append((tag, props[key]))


def validate(pages):
    trees = {}
    titles = set()
    descriptions = set()
    for path, raw in pages.items():
        slug, lang = PAGES[path]
        page = Links()
        page.feed(raw)
        trees[path] = page
        require(
            page.headings == 1 and f'<html lang="{lang}">' in raw,
            f"Language or heading: {path}",
        )
        require(
            raw.count('rel="canonical"') == 1
            and f'rel="canonical" href="{SITE + path}"' in raw,
            path,
        )
        for locale, prefix in {**LANGS, "x-default": ""}.items():
            require(
                f'hreflang="{locale}" href="{SITE + prefix + slug}"' in raw,
                "Missing alternate: " + path,
            )
        schema = json.loads(
            raw.split('<script type="application/ld+json">')[1].split("</script>")[0]
        )
        require(
            schema["url"] == SITE + path and schema["inLanguage"] == lang,
            "Invalid schema: " + path,
        )
        titles.add(raw.split("<title>")[1].split("</title>")[0])
        descriptions.add(schema["description"])
    require(
        len(titles) == len(descriptions) == len(pages),
        "Page titles or descriptions are duplicated",
    )
    for path, page in trees.items():
        for tag, link in page.items:
            full = urljoin(SITE + path, link)
            u = urlsplit(full)
            if not full.startswith(SITE):
                require(
                    tag == "a"
                    and u.scheme == "https"
                    and u.hostname
                    in (
                        "github.com",
                        "developer-docs.amazon.com",
                        "developer-docs.amazon",
                    ),
                    f"Unexpected dependency: {link}",
                )
                continue
            key, _, fragment = full.removeprefix(SITE).partition("#")
            require(
                key in pages or key in FILES or key in (DEMO, TOUR),
                f"{path}: broken resource {link}",
            )
            if fragment:
                require(
                    key in trees and fragment in trees[key].ids,
                    f"{path}: unknown fragment {link}",
                )


def gallery_rows():
    # The public tour and downloaded booklet use exactly the same image list
    # and localized labels. Read only the literal array, never execute JS.
    source = (ROOT / FILES["site.js"]).read_text(encoding="utf-8")
    data = source.split("const screens = ", 1)[1].split("let active", 1)[0].strip()
    rows = ast.literal_eval(data)
    require(
        isinstance(rows, list)
        and all(
            isinstance(row, list)
            and len(row) == 7
            and all(isinstance(v, str) and v.strip() for v in row)
            for row in rows
        ),
        "Invalid bilingual slide data",
    )
    ids = {row[0] for row in rows}
    require(
        len(ids) == len(rows)
        and {"amazon-queue", "store-workload", "case-playbook", "draft-review"}
        <= ids
        <= IMAGES,
        "Duplicate, missing or unapproved gallery asset",
    )
    return rows


def build_booklet(slides, assets):
    template = (ROOT / "presentation/tour.html").read_text(encoding="utf-8")
    version = json.loads((ROOT / "frontend/product/identity.json").read_text())[
        "edition"
    ]

    def url(mime, path):
        return (
            "data:" + mime + ";base64," + base64.b64encode(assets[path]).decode("ascii")
        )

    embedded = [
        [url("image/png", f"showcase/{name}.png"), *labels] for name, *labels in slides
    ]
    raw = json.dumps(embedded, ensure_ascii=False, separators=(",", ":")).replace(
        "<", "\\u003c"
    )
    page = (
        template.replace("<!-- LOGO -->", url("image/svg+xml", "mark.svg"))
        .replace("<!-- EDITION -->", escape(version))
        .replace("/* SLIDES */", raw)
    )
    require(page.count("data:image/png;base64,") == len(slides), "Incomplete booklet")
    require(
        "http:" not in page and "https:" not in page,
        "Unexpected external URL in booklet",
    )
    return page.encode("utf-8")


def validate_offline(archive):
    # All relative navigations must still resolve after unpacking to file://,
    # including pages in the second language and the standalone booklet.
    entries = set(archive.namelist())
    for member in entries:
        if not member.endswith(".html") or member == TOUR:
            continue
        page = Links()
        page.feed(archive.read(member).decode("utf-8"))
        for _, link in page.items:
            address = urlsplit(link)
            if address.scheme or not address.path:
                continue
            key = posixpath.normpath(
                posixpath.join(posixpath.dirname(member), unquote(address.path))
            )
            require(key in entries, f"Unresolved offline link: {member}: {link}")


def build_offline(pages, assets):
    """Directory URLs need explicit index files on a file:// filesystem."""
    buf = io.BytesIO()
    with zipfile.ZipFile(buf, "w", compression=zipfile.ZIP_STORED) as archive:

        def add(name, data):
            # Stable archive bytes across checkouts, independent of mtimes.
            info = zipfile.ZipInfo(name)
            info.create_system = 3
            info.external_attr = 0o100644 << 16
            archive.writestr(info, data)

        for path, doc in sorted(pages.items()):
            doc = re.sub(
                r'<a [^>]*class="[^"]*download-demo[^"]*"[^>]*>.*?</a>', "", doc
            )
            require(DEMO not in doc, "Offline link points to the zip itself")

            def directory(match):
                target = match.group(1)
                resource, sep, fragment = target.partition("#")
                if resource.endswith("/") and not urlsplit(resource).scheme:
                    return f'href="{resource}index.html{sep}{fragment}"'
                return match.group(0)

            doc = re.sub(r'href="([^"]+)"', directory, doc)
            add(path + "index.html", doc.encode("utf-8"))
        for name, data in sorted(assets.items()):
            add(name, data)
    with zipfile.ZipFile(buf) as archive:
        require(archive.testzip() is None, "Offline demo CRC mismatch")
        validate_offline(archive)
        require(
            len(archive.namelist()) == len(pages) + len(assets),
            "Offline gallery is incomplete",
        )
    return buf.getvalue()


def sitemap():
    root = ET.Element("urlset", xmlns="http://www.sitemaps.org/schemas/sitemap/0.9")
    for path in PAGES:
        ET.SubElement(ET.SubElement(root, "url"), "loc").text = SITE + path
    ET.indent(root)
    return ET.tostring(root, encoding="utf-8", xml_declaration=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "--out", type=Path, help="A new empty directory; omit for validation only."
    )
    args = parser.parse_args()
    for path in (
        "README.md",
        "README.en.md",
        "README_CN.md",
        "README-Amazon.md",
        "README-Amazon.zh-CN.md",
        "docs/isle/verification.md",
        "docs/isle/search-and-inbox.md",
        "docs/isle/amazon-message-ingestion.md",
        "docs/isle/SDD-2.1.md",
        "README-Seller-Access.zh-CN.md",
        "README-Seller-Access.md",
        "docs/isle/SDD-2.2-dual-graph-memory.md",
        "docs/isle/SDD-2.3-merchant-consent.md",
        "docs/isle/SDD-2.4-paid-feature-fusion.md",
        "docs/isle/SDD-2.5-commercial-ops.md",
        "deploy/chatwoot/README.md",
        "deploy/chatwoot/PORTAL.md",
        "deploy/chatwoot/ACCEPTANCE-2.md",
    ):
        check_markdown(ROOT / path)
    pages = {path: render(path, slug, lang) for path, (slug, lang) in PAGES.items()}
    validate(pages)
    for name in ("site.js", "guide.js", "consent.js", "operations.js"):
        js = (ROOT / FILES[name]).read_text(encoding="utf-8")
        require(
            not re.search(r"\b(fetch|XMLHttpRequest|WebSocket|sendBeacon)\b", js),
            "Unexpected network API in " + name,
        )
    slides = gallery_rows()
    if args.out:
        dest = args.out.resolve()
        require(
            not dest.exists() or (dest.is_dir() and not any(dest.iterdir())),
            "Output must be empty",
        )
        dest.mkdir(exist_ok=True, parents=True)
    assets = {}
    for name, source in FILES.items():
        path = ROOT / source
        require(
            not path.is_symlink() and path.resolve().is_relative_to(ROOT),
            f"Unsafe asset: {path}",
        )
        raw = path.read_bytes()
        require(raw and len(raw) < 4 * 1024 * 1024, f"Invalid asset size: {path}")
        if name.endswith(".png"):
            require(raw.startswith(b"\x89PNG\r\n\x1a\n"), f"Invalid screenshot: {path}")
        assets[name] = raw
        if args.out:
            target = dest / name
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(path, target)
            require(
                hashlib.sha256(raw).digest()
                == hashlib.sha256(target.read_bytes()).digest(),
                name,
            )
    assets[TOUR] = build_booklet(slides, assets)
    if args.out:
        (dest / TOUR).write_bytes(assets[TOUR])
    archive = build_offline(pages, assets)
    if args.out:
        (dest / DEMO).write_bytes(archive)
        for path, doc in pages.items():
            folder = dest / path
            folder.mkdir(exist_ok=True, parents=True)
            (folder / "index.html").write_text(doc, encoding="utf-8")
        (dest / "sitemap.xml").write_bytes(sitemap())
    print(
        f"OK · {len(pages)} canonical pages · {len(IMAGES)} screenshots · {len(slides)} tour tabs · sitemap · offline ZIP · {len(assets)} assets"
    )


if __name__ == "__main__":
    main()
