#!/usr/bin/env python3
"""Local integration environment. User data and secrets live OUTSIDE the checkout."""

import argparse
import fcntl
import hashlib
import json
import os
import platform
import secrets
import shutil
import signal
import socket
import subprocess as sp
import sys
import tempfile
import time
from pathlib import Path
from urllib.error import HTTPError, URLError
from urllib.request import Request, urlopen

from amazon_lab import (
    prepare_amazon,
    prepare_handoffs,
    prepare_merchant_demo,
    prepare_shared_policy,
)
from seed_kb import provision

DIR = Path(__file__).resolve().parent
ROOT = DIR.parents[1]
# A clone never inherits an adjacent lab's credentials or state.
default_home = ROOT.parent / "isle-desk-data"
HOME = Path(os.getenv("WK_SUPPORT_HOME", str(default_home))).resolve()
if HOME == ROOT or ROOT in HOME.parents:
    raise SystemExit("WK_SUPPORT_HOME must be outside the source checkout")
RUN = HOME / "run"
TOOLS = HOME / "toolchains"
LOG = HOME / "buildlogs"
ENV = RUN / "server.env"
STACK = RUN / "stack.env"
WEB = ROOT / "frontend/dist"
WK = RUN / "wknew"
PORTAL = RUN / "service-portal"
PORTAL_CONFIG = RUN / "portal.json"
WEB_URL = "http://127.0.0.1:18185"
CW_URL = "http://127.0.0.1:18385"
KB_URL = "http://127.0.0.1:18735"
GUEST_URL = "http://127.0.0.1:18187"
WEIGHTS = "https://huggingface.co/Xenova/bge-small-zh-v1.5/resolve/75c43b069aac4d136ba6bc1122f995fedcfd2781/"
SEED = "WK_SEED_JSON:"
os.umask(0o077)


def write_private(path, value):
    tmp = path.with_suffix(".new-" + secrets.token_hex(5))
    tmp.write_text(
        value
        if isinstance(value, str)
        else json.dumps(value, ensure_ascii=False, indent=2)
    )
    tmp.chmod(0o600)
    tmp.replace(path)


def run(args, name, cwd=ROOT, env=None, **opts):
    print("→ " + name, flush=True)
    with open(LOG / (name + ".log"), "ab") as log:
        result = sp.run(
            args, cwd=cwd, stdout=log, stderr=sp.STDOUT, env=env, check=False, **opts
        )
    if result.returncode:
        raise RuntimeError(f"{name} 未通过，请在本机查看 {LOG / name}.log")


def compose(*args):
    return [
        "docker",
        "compose",
        "-p",
        "weknora-chatwoot-lab",
        "-f",
        str(DIR / "compose.yml"),
        "--env-file",
        str(STACK),
        *args,
    ]


def get(url, timeout=3):
    with urlopen(url, timeout=timeout) as response:
        return response.read()


def wait(url, timeout=70):
    for _ in range(timeout):
        try:
            get(url, 2)
            return
        except (URLError, TimeoutError, OSError):
            time.sleep(1)
    raise RuntimeError(f"{url} 没有就绪，查看 {LOG}")


def get_pid(name):
    p = RUN / (name + ".pid")
    if not p.exists():
        return None
    pid = int(p.read_text())
    if pid <= 1:
        raise RuntimeError("PID 文件有误")
    proc = sp.run(
        ["ps", "-p", str(pid), "-o", "command="],
        capture_output=True,
        text=True,
        check=False,
    )
    expected = {
        "wk": (str(WK),),
        "bge": (str(DIR / "lab_embed.py"),),
        # Allow stopping the previous release's process on the first upgrade.
        "visitor": (str(PORTAL), str(DIR / "lab_visitor.py")),
    }[name]
    return (
        pid
        if proc.returncode == 0 and any(x in proc.stdout for x in expected)
        else None
    )


def stop_service(name):
    pid = get_pid(name)
    if not pid:
        return
    print("停止 " + name, flush=True)
    os.kill(pid, signal.SIGTERM)
    for _ in range(70):
        if get_pid(name) is None:
            (RUN / (name + ".pid")).unlink(missing_ok=True)
            return
        time.sleep(0.3)
    raise RuntimeError(f"{name} 未结束，未删除任何数据。")


def spawn(name, command, port, **extra):
    if get_pid(name):
        return
    with socket.socket() as sock:
        sock.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
        try:
            sock.bind(("127.0.0.1", port))
        except OSError as e:
            raise RuntimeError(f"本机端口 {port} 已被占用，不覆盖现有服务。") from e
    env = {
        k: v
        for k, v in os.environ.items()
        if k in ("HOME", "PATH", "LANG", "TMPDIR", "LC_ALL", "TMP", "TZ")
    }
    env.update(extra)
    with open(LOG / (name + "-active.log"), "ab") as log:
        p = sp.Popen(
            command,
            cwd=ROOT,
            start_new_session=True,
            stdout=log,
            stderr=sp.STDOUT,
            stdin=sp.DEVNULL,
            env=env,
        )
    write_private(RUN / (name + ".pid"), str(p.pid))


def build(force=False):
    go = shutil.which("go")
    if not go and sys.platform == "darwin" and platform.machine() == "arm64":
        candidates = sorted(
            (Path.home() / "go/pkg/mod/golang.org").glob(
                "toolchain@v0.0.1-go1.26.*.darwin-arm64/bin/go"
            ),
            key=lambda x: len(str(x)),
            reverse=True,
        )
        if candidates:
            go = str(candidates[0])
    if force or not WK.exists() or not PORTAL.exists():
        if not go:
            raise RuntimeError("需要 Go 1.26+ 与 C 编译器")
        env = dict(
            os.environ,
            CGO_ENABLED="1",
            CGO_CFLAGS="-Wno-deprecated-declarations",
            GOMAXPROCS="4",
        )
        if sys.platform == "darwin":
            env["CGO_LDFLAGS"] = "-Wl,-no_warn_duplicate_libraries"
        if (HOME / "cache/gomod").exists():
            env.update(
                GOMODCACHE=str(HOME / "cache/gomod"),
                GOCACHE=str(HOME / "cache/gobuild"),
            )
        dest = WK.with_suffix(".next")
        run(
            [
                go,
                "build",
                "-tags",
                "sqlite_fts5",
                "-ldflags",
                "-s -w -X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=warn",
                "-o",
                str(dest),
                "./cmd/server",
            ],
            "server-build",
            env=env,
        )
        portal_build = PORTAL.with_suffix(".next")
        run(
            [go, "build", "-ldflags", "-s -w", "-o", str(portal_build), "./cmd/portal"],
            "portal-build",
            env=env,
        )
        portal_build.replace(PORTAL)
        dest.replace(WK)
    if (
        force
        or not (WEB / "index.html").exists()
        or not (WEB / "product-ready.txt").exists()
    ):
        if not shutil.which("npm"):
            raise RuntimeError("需要 Node.js 22.16+ 和 npm")
        lock = hashlib.sha256(
            (WEB.parent / "package-lock.json").read_bytes()
        ).hexdigest()
        stamp = WEB.parent / "node_modules/.isle-deps"
        if (
            not (WEB.parent / "node_modules/.bin/vite").exists()
            or not stamp.is_file()
            or stamp.read_text() != lock
        ):
            run(
                ["npm", "ci", "--no-fund", "--no-audit", "--prefer-offline"],
                "npm-install",
                cwd=ROOT / "frontend",
            )
            write_private(stamp, lock)
        # Never let a failed build empty the currently served web directory.
        # Keep all renames on the same volume, including the rollback path.
        with tempfile.TemporaryDirectory(
            prefix=".wk-build-", dir=WEB.parent
        ) as staging:
            new = Path(staging) / "dist"
            old = Path(staging) / "previous"
            run(
                ["npm", "run", "build", "--", "--outDir", str(new)],
                "frontend-build",
                cwd=WEB.parent,
            )
            if not (new / "index.html").is_file() or not (new / "assets").is_dir():
                raise RuntimeError("前端构建不完整，保留原有页面。")
            (new / "product-ready.txt").write_text("ready")
            if WEB.is_symlink():
                raise RuntimeError("请手动更新指向其他目录的 frontend/dist。")
            if WEB.exists():
                WEB.rename(old)
            try:
                new.rename(WEB)
            except OSError:
                if old.exists():
                    old.rename(WEB)
                raise


def prepare_model():
    target = TOOLS / ".venv/bin/python"
    if not target.exists():
        if not shutil.which("uv"):
            raise RuntimeError("首次运行需要 uv 创建 Python 3.13 环境")
        run(["uv", "venv", "--python", "3.13", str(TOOLS / ".venv")], "venv")
    if sp.run(
        [
            str(target),
            "-c",
            'import numpy,onnxruntime,tokenizers;assert hasattr(tokenizers.Tokenizer,"encode_batch")',
        ],
        capture_output=True,
        check=False,
    ).returncode:
        run(
            [
                "uv",
                "pip",
                "install",
                "--python",
                str(target),
                "onnxruntime>=1.20,<2",
                "tokenizers==0.22.2",
                "numpy>=1.26,<3",
            ],
            "bge-dependencies",
        )
    for dest, src, digest in [
        (
            "tokenizer.json",
            "tokenizer.json",
            "48cea5d44424912a6fd1ea647bf4fe50b55ab8b1e5879c3275f80e339e8fae26",
        ),
        (
            "bge.onnx",
            "onnx/model_quantized.onnx",
            "15b717c382bcb518ba457b93ea6850ede7f4f1cd8937454aa06972366cd19bcc",
        ),
    ]:
        path = TOOLS / dest
        if not path.is_file():
            run(
                [
                    "curl",
                    "-fLsS",
                    "--retry",
                    "3",
                    "--max-time",
                    "900",
                    WEIGHTS + src,
                    "-o",
                    str(path) + ".part",
                ],
                "model-download",
            )
            Path(str(path) + ".part").replace(path)
        if hashlib.sha256(path.read_bytes()).hexdigest() != digest:
            raise RuntimeError(f"模型校验失败：{dest}")
    spawn("bge", [str(target), str(DIR / "lab_embed.py")], 18735, BGE_DIR=str(TOOLS))
    wait(KB_URL + "/api/version")


def api(path, body=None, token=None, tenant=None, method=None, key=None):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    if tenant:
        headers["X-Tenant-ID"] = str(tenant)
    if key:
        headers["Idempotency-Key"] = key
    req = Request(
        WEB_URL + "/api/v1/" + path,
        None if body is None else json.dumps(body).encode(),
        headers=headers,
        method=method,
    )
    with urlopen(req, timeout=35) as resp:
        return json.load(resp)


def lab_user(login, create=True):
    path = RUN / (login + ".json")
    if not path.exists() and create:
        info = {
            "email": login + "@wk.example",
            "password": "Wk!3" + secrets.token_hex(12),
            "username": "Support" + login,
        }
        api("auth/register", info)
        write_private(path, info)
    info = json.loads(path.read_text())
    return api("auth/login", {k: info[k] for k in ("email", "password")})


def seed_weknora(seed):
    owner = lab_user("operator")
    tenant = owner["active_tenant"]["id"]

    def operation(path, body=None):
        return api(path, body, owner["token"], tenant)

    ids = provision(operation)
    reader = lab_user("second")
    if not any(x["tenant_id"] == tenant for x in reader["memberships"]):
        operation(
            "tenants/" + str(tenant) + "/members",
            {"email": reader["user"]["email"], "role": "viewer"},
        )
    channels = seed["channels"]
    bindings = []
    for i, user in enumerate(seed["agents"]):
        write_private(RUN / ("support-" + str(i + 1) + ".token"), user["token"])
    for channel in channels:
        members = [
            {
                "user_id": owner["user"]["id"],
                "agent_id": seed["agents"][0]["id"],
                "token_file": "support-1.token",
                "reply": True,
                "manage": True,
            }
        ]
        if channel["id"] == "outdoor":
            members.append(
                {
                    "user_id": reader["user"]["id"],
                    "agent_id": seed["agents"][1]["id"],
                    "token_file": "support-2.token",
                    "reply": False,
                    "manage": False,
                }
            )
        bindings.append(
            {
                "id": channel["id"],
                "name": channel["name"],
                "base_url": CW_URL,
                "account_id": seed["account_id"],
                "inbox_id": channel["inbox_id"],
                "tenant_id": tenant,
                "knowledge_base_ids": [ids[channel["id"]]],
                "members": members,
            }
        )
    write_private(RUN / "bindings.json", {"bindings": bindings})
    write_private(RUN / "site.json", {"website_token": channels[0]["website_token"]})
    for _ in range(30):
        info = [
            operation("knowledge-bases/" + k + "/knowledge?page=1&page_size=50")["data"]
            for k in ids.values()
        ]
        if all(
            rows and all(d["parse_status"] == "completed" for d in rows)
            for rows in info
        ):
            write_private(RUN / "lab-ready", "ready")
            return
        time.sleep(1)
    raise RuntimeError("示例知识库未完成索引，请查看日志。")


def prepare_snippets():
    # Migrate only the two known local fixture bindings once, not arbitrary
    # user-managed installations. Leave all existing ACLs/codes intact.
    path = RUN / "bindings.json"
    marker = RUN / "snippets-ready"
    if marker.exists():
        return
    doc = json.loads(path.read_text())
    codes = {
        "outdoor": ["outdoor-size", "outdoor-exchange"],
        "light": ["light-package", "light-exchange"],
    }
    if {item["id"] for item in doc["bindings"]} != set(codes) or not all(
        item["base_url"] == CW_URL for item in doc["bindings"]
    ):
        return
    run(
        compose("exec", "-T", "rails", "bundle", "exec", "rails", "runner", "-"),
        "sample-snippets",
        input=(DIR / "seed_snippets.rb").read_bytes(),
        timeout=180,
    )
    for item in doc["bindings"]:
        item.setdefault("snippet_codes", codes[item["id"]])
    write_private(path, doc)
    write_private(marker, "ready")


def start():
    if not STACK.exists():
        # A second checkout must never reconfigure the first checkout's volumes.
        volumes = sp.run(
            [
                "docker",
                "volume",
                "ls",
                "-q",
                "--filter",
                "label=com.docker.compose.project=weknora-chatwoot-lab",
            ],
            check=True,
            capture_output=True,
            text=True,
            timeout=20,
        )
        if volumes.stdout.strip():
            raise RuntimeError(
                "已存在本机 Chatwoot 测试数据卷，请使用原来的 WK_SUPPORT_HOME，避免覆盖配置。"
            )
        write_private(
            STACK,
            "".join(
                f"{k}={secrets.token_hex(64 if k == 'CW_LAB_SECRET' else 32)}\n"
                for k in ["CW_LAB_SECRET", "CW_DB_PASS", "CW_CACHE_PASS"]
            ),
        )
    if not ENV.exists():
        config = {
            "DB_DRIVER": "sqlite",
            "DB_PATH": str(RUN / "weknora.db"),
            "AUTO_MIGRATE": "true",
            "RETRIEVE_DRIVER": "sqlite",
            "STORAGE_TYPE": "local",
            "LOCAL_STORAGE_BASE_DIR": str(RUN / "files"),
            "STREAM_MANAGER_TYPE": "memory",
            "GIN_MODE": "release",
            "LOG_LEVEL": "warn",
            "NEO4J_ENABLE": "false",
            "WEKNORA_SANDBOX_MODE": "disabled",
            "ENABLE_GRAPH_RAG": "false",
            "WEKNORA_WEB_DIR": str(WEB),
            "SYSTEM_AES_KEY": secrets.token_hex(16),
            "JWT_SECRET": secrets.token_hex(48),
            "SERVER_HOST": "127.0.0.1",
            "SERVER_PORT": "18185",
            "WEKNORA_CHATWOOT_CONFIG": str(RUN / "bindings.json"),
            "DISABLE_REGISTRATION": "false",
            "CONCURRENCY_POOL_SIZE": "2",
            "DOCREADER_ADDR": "127.0.0.1:18757",
            "DOCREADER_TRANSPORT": "grpc",
            "TZ": "Asia/Shanghai",
            "OLLAMA_BASE_URL": KB_URL,
        }
        write_private(ENV, "".join(f'{k}="{v}"\n' for k, v in config.items()))
    build()
    prepare_model()
    new = not (RUN / "lab-ready").exists()
    if new:
        run(
            compose(
                "run", "--rm", "rails", "bundle", "exec", "rails", "db:chatwoot_prepare"
            ),
            "ce-migrate",
        )
    run(compose("up", "-d", "rails", "worker"), "ce-up")
    wait(CW_URL + "/api", 120)
    spawn("wk", [str(WK)], 18185, ENV_FILE=str(ENV))
    wait(WEB_URL + "/health", 90)
    wait(WEB_URL + "/platform/support", 8)
    if new:
        print("→ 写入本机隔离的测试会话和知识库", flush=True)
        p = sp.run(
            compose("exec", "-T", "rails", "bundle", "exec", "rails", "runner", "-"),
            input=(DIR / "seed.rb").read_bytes(),
            capture_output=True,
            timeout=180,
            check=False,
        )
        raw = next(
            (
                line[len(SEED) :]
                for line in p.stdout.decode(errors="replace").splitlines()
                if line.startswith(SEED)
            ),
            None,
        )
        if p.returncode or not raw:
            raise RuntimeError(
                "测试数据初始化失败；检查本机 Chatwoot 数据库和 Rails 版本"
            )
        seed_weknora(json.loads(raw))
    prepare_snippets()
    prepare_amazon(RUN, DIR, CW_URL, compose, write_private)
    prepare_merchant_demo(RUN, CW_URL, lab_user, api, write_private)
    prepare_handoffs(RUN, CW_URL, lab_user, api, write_private)
    prepare_shared_policy(RUN, CW_URL, lab_user, api, write_private)
    if not PORTAL_CONFIG.exists():
        site = json.loads((RUN / "site.json").read_text())
        write_private(
            PORTAL_CONFIG,
            {
                "listen": "127.0.0.1:18187",
                "origin": GUEST_URL,
                "upstream": CW_URL,
                "title": "青岚户外旗舰店",
                "website_token": site["website_token"],
                "session_key": secrets.token_hex(32),
            },
        )
    spawn("visitor", [str(PORTAL)], 18187, ISLE_PORTAL_CONFIG=str(PORTAL_CONFIG))
    wait(GUEST_URL + "/")
    status()


def status():
    for name, url in [
        ("主应用", WEB_URL + "/health"),
        ("消息服务", CW_URL + "/api"),
        ("本地嵌入", KB_URL + "/api/version"),
        ("网站访客", GUEST_URL + "/"),
    ]:
        try:
            get(url)
            print("✓", name, url, flush=True)
        except (OSError, URLError):
            raise RuntimeError(f"{name} 未就绪，请运行 start")
    if b"<!doctype html" not in get(WEB_URL + "/platform/support").lower():
        raise RuntimeError("前端资源未就绪，请先 build 然后 restart")
    print("澄屿工作台：" + WEB_URL + "/platform/support")


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument(
        "action",
        choices=[
            "start",
            "stop",
            "status",
            "build",
            "account",
            "verify",
            "verify-mail",
            "restart",
        ],
    )
    args = parser.parse_args()
    for p in (RUN, TOOLS, LOG, RUN / "files"):
        p.mkdir(exist_ok=True, parents=True)
    if args.action == "account":
        if not (RUN / "lab-ready").is_file():
            raise RuntimeError("请先启动融合版，完成本机账号初始化。")
        if not sys.stdout.isatty():
            raise RuntimeError("请在本机终端查看，不要重定向输出。")
        for name in ("operator", "second"):
            u = json.loads((RUN / (name + ".json")).read_text())
            print(
                "主坐席"
                if name == "operator"
                else "只读坐席（需切换到主坐席工作空间）",
                u["email"],
                u["password"],
            )
        return
    if args.action == "verify-mail":
        if not (RUN / "amazon-demo-ready").exists():
            raise RuntimeError("请先初始化本机模拟邮件收件箱。")
        result = sp.run(
            compose("exec", "-T", "rails", "bundle", "exec", "rails", "runner", "-"),
            input=(DIR / "verify_inbound.rb").read_bytes(),
            capture_output=True,
            timeout=180,
            check=False,
        )
        checks = [
            line
            for line in result.stdout.decode(errors="replace").splitlines()
            if line.startswith("ISLE_MAIL_PASS:")
        ]
        for line in checks:
            print("PASS:", line.partition(":")[2])
        if result.returncode or len(checks) != 13:
            raise RuntimeError("模拟邮件验收失败；请核对本机 CE 版本和两个演示收件箱。")
        return
    if args.action == "verify":
        from verify import verify

        verify()
        return
    if args.action == "status":
        status()
        return
    # Two fast double-clicks must not race a first boot or regenerate secrets.
    with (RUN / "launcher.lock").open("a") as lock:
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError as e:
            raise RuntimeError("本机融合版正在启动、停止或构建，请稍后再试。") from e
        if args.action == "build":
            build(True)
            return
        if args.action in ("stop", "restart"):
            for n in ("visitor", "wk", "bge"):
                stop_service(n)
            if args.action == "stop":
                if STACK.exists():
                    run(compose("stop"), "ce-stop")
                print("本机验收服务已停止，保留原有数据库和配置。")
                return
        start()


if __name__ == "__main__":
    try:
        main()
    except HTTPError as e:
        sys.exit(f"请求失败 HTTP {e.code}，请检查本机日志。")
    except (RuntimeError, OSError, ValueError, sp.SubprocessError) as e:
        sys.exit(str(e))
