"""Local-only synthetic message fixtures. No production mail or Amazon traffic."""

import json
import subprocess as sp


def prepare_amazon(run_dir, scripts_dir, origin, compose, write_private):
    path = run_dir / "bindings.json"
    marker = run_dir / "amazon-demo-ready"
    if marker.exists() or not (run_dir / "lab-ready").exists():
        return
    doc = json.loads(path.read_text())
    website = {item["id"]: item for item in doc["bindings"]}
    if set(website) != {"outdoor", "light"} or not all(
        item["base_url"] == origin and "amazon" not in item for item in website.values()
    ):
        return
    fixture = sp.run(
        compose("exec", "-T", "rails", "bundle", "exec", "rails", "runner", "-"),
        input=(scripts_dir / "seed_amazon.rb").read_bytes(),
        capture_output=True,
        timeout=180,
        check=False,
    )
    line = next(
        (
            row
            for row in fixture.stdout.decode(errors="replace").splitlines()
            if row.startswith("ISLE_AMAZON:")
        ),
        "",
    )
    if fixture.returncode or not line:
        raise RuntimeError(
            "亚马逊邮件样例初始化失败，请确认本机使用配套的 CE 镜像和测试库。"
        )
    meta = json.loads(line.split(":", 1)[1])
    fixture_map = {
        "amz-us": ("outdoor", "DEMO_TRAIL", "ATVPDKIKX0DER"),
        "amz-uk": ("light", "DEMO_LAMP", "A1F83G8C2ARO7P"),
    }
    if len(meta["boxes"]) != 2 or {b["id"] for b in meta["boxes"]} != set(fixture_map):
        raise RuntimeError("未找到配套演示收件箱")
    for entry in meta["boxes"]:
        alias, seller, market = fixture_map[entry["id"]]
        src = website[alias]
        operators = [
            {**m, "reply": False, "amazon_review": True}
            for m in src["members"]
            if m["agent_id"] == meta["agent"] and m["manage"] and m["reply"]
        ]
        if src["account_id"] != meta["account"] or len(operators) != 1:
            raise RuntimeError("演示数据和本地坐席不匹配，未修改绑定。")
        doc["bindings"].append(
            {
                **src,
                "id": entry["id"],
                "name": entry["name"],
                "inbox_id": entry["inbox_id"],
                "members": operators,
                "amazon": {
                    "mode": "demo",
                    "seller_id": seller,
                    "marketplace_id": market,
                    "mailbox": entry["mailbox"],
                    "response_hours": 24,
                },
            }
        )
    write_private(path, doc)
    write_private(marker, "ready")


def check_amazon(ask, boxes, viewer, require, expect_status):
    stores = {b["id"]: b for b in boxes if b.get("amazon")}
    require(set(stores) == {"amz-us", "amz-uk"}, "two Amazon demo inboxes")
    for slug, site, suffix, shipping, kb in (
        ("amz-us", "US", "1001", "MERCHANT", "青岚户外"),
        ("amz-uk", "UK", "2002", "AMAZON", "栖木家居"),
    ):
        current = stores[slug]
        if current["amazon"]["mode"] != "demo":
            raise RuntimeError("验收仅运行于本机模拟店，不核对真实订单。")
        require(
            current["amazon"]["site"] == site
            and current["amazon"]["mode"] == "demo"
            and not current["reply"]
            and current["amazon_review"],
            "explicit demo mode, drafts only: " + site,
        )
        require(
            "mailbox" not in str(current) and "seller_id" not in str(current),
            "private mapping omitted: " + site,
        )
        base = "/" + slug + "/conversations"
        require(
            expect_status(lambda base=base: ask(base, who=viewer), {403, 404}),
            "unbound user denied: " + site,
        )
        inbox = ask(base + "?scope=all&status=open")
        rows = inbox["conversations"]
        require(
            all(
                item["binding"] == slug
                and set(item) == {"id", "binding", "filter", "visibility", "removable"}
                and set(item["filter"])
                == {"intent", "ownership", "urgency", "handoff", "ordering"}
                for item in inbox.get("views") or []
            )
            and all(
                {"pending", "review", "version", "inbound", "pins"}
                <= row.get("triage", {}).keys()
                for row in rows
            ),
            "store-scoped views and handoff projection: " + site,
        )
        require(
            len(rows) >= 2
            and all(r["channel"] == "Email" and not r["can_reply"] for r in rows),
            "inbound email projection: " + site,
        )
        row = next(
            (
                r
                for r in rows
                if r["can_draft"]
                and r["customer"] == ("Casey M." if site == "US" else "Jamie S.")
            ),
            None,
        )
        require(row is not None, "assigned agent can draft: " + site)
        thread = base + "/" + str(row["id"])
        history = ask(thread + "/messages")
        require(
            len(history["messages"]) == 1
            and "000-0000000" not in str(history)
            and "@buyer.example" not in str(history),
            "MIME replay deduplicated and masked: " + site,
        )
        revision = history["conversation"]["revision"]
        info = ask(thread + "/amazon/order", {"revision": revision})
        require(
            info["number_suffix"] == suffix
            and info["fulfilled_by"] == shipping
            and info["mode"] == "demo"
            and info["site"] == site,
            "read-only demo order: " + site,
        )
        require(
            expect_status(
                lambda thread=thread, revision=revision: ask(
                    thread + "/amazon/order",
                    {"revision": revision, "order_id": "000-0000000-1234567"},
                ),
                {400},
            ),
            "client-specified order refused: " + site,
        )
        hits = ask(thread + "/search", {"query": "换货运费"})
        require(
            hits and all(h["knowledge_base"].startswith(kb) for h in hits),
            "store evidence isolation: " + site,
        )
        memory = ask(thread + "/memory")
        require(
            memory["revision"] == revision
            and memory["writable"]
            and memory["order"]["state"] == "checked"
            and memory["order"]["suffix"] == suffix,
            "case projection matches verified order: " + site,
        )
        require(
            "000-0000000" not in str(memory)
            and "@buyer.example" not in str(memory)
            and "token" not in str(memory)
            and "customer" not in memory
            and "draft" not in memory,
            "handoff excludes raw mail, order IDs and drafts: " + site,
        )
        require(
            expect_status(
                lambda thread=thread: ask(thread + "/memory", who=viewer), {403, 404}
            ),
            "unbound agent cannot restore memory: " + site,
        )
        check_workflow(
            ask, require, expect_status, thread, memory, site, kb, suffix, viewer
        )
        context = ask(
            thread + "/memory/recall",
            {"revision": revision, "version": memory["version"], "language": "zh"},
        )
        require(
            not context["partial"]
            and all(
                ref["knowledge_base"].startswith(kb)
                for ref in context["pinned"] + context["matches"]
            )
            and len(context["pinned"]) + context["skipped"] == len(memory["evidence"]),
            "pinned and fresh references reauthorized: " + site,
        )
        require(
            expect_status(
                lambda thread=thread, revision=revision, memory=memory: ask(
                    thread + "/memory",
                    {
                        "revision": revision,
                        "version": memory["version"],
                        "action": "pending",
                        "key": "delivery",
                        "note": "raw",
                    },
                ),
                {400},
            ),
            "free-text memory rejected: " + site,
        )


def check_workflow(
    ask, require, expect_status, thread, memory, site, kb, suffix, viewer
):
    """Preview only. Do not apply a plan, save a view, or deliver a message."""
    revision = memory["revision"]
    version = memory["version"]
    plan = ask(
        thread + "/playbook",
        {
            "revision": revision,
            "version": version,
            "recipe": "exchange",
            "apply": False,
        },
    )
    expected = {"delivery", "packaging", "return_fee", "replacement"}
    proposed = plan["add"] + plan["keep"] + plan["skipped"]
    require(
        not plan["applied"]
        and set(proposed) == expected
        and len(proposed) == len(expected)
        and not set(plan["add"]) & {task["key"] for task in memory["tasks"]},
        "playbook preserves all recorded checks: " + site,
    )
    preview = ask(thread + "/copilot", {"revision": revision, "mode": "draft"})
    stamp = preview["review"]
    require(
        preview["engine"] == "kb-grounded"
        and preview["grounded"]
        and len(preview["evidence"]) == 1
        and preview["evidence"][0]["knowledge_base"].startswith(kb)
        and preview["target_lang"] == "en"
        and suffix in preview["draft"]
        and "000-0000000" not in str(preview)
        and "@buyer.example" not in str(preview),
        "local bilingual draft uses one authorized policy and checked suffix: " + site,
    )
    shipping_terms = {
        "US": ("the buyer pays", "买家承担", "free pickup"),
        "UK": ("free pickup", "店铺承担", "the buyer pays"),
    }
    included, translated, excluded = shipping_terms[site]
    require(
        included in preview["draft"].lower()
        and translated in preview["translation"]
        and excluded not in preview["draft"].lower(),
        "opposing store postage terms do not leak: " + site,
    )
    require(
        set(preview["pending_checks"])
        == {x["key"] for x in memory["tasks"] if x["state"] != "done"}
        and stamp["version"] == version
        and stamp["incoming"] == memory["incoming_id"]
        and stamp["order_checked"]
        and set(stamp)
        == {
            "incoming",
            "incoming_version",
            "order_checked",
            "revision",
            "sources",
            "version",
        }
        and stamp["sources"]
        == [
            {"chunk": ref["chunk_id"], "version": ref["version"]}
            for ref in preview["evidence"]
        ],
        "review contains version stamps, not buyer text: " + site,
    )
    endpoint = thread + "/copilot/review"
    require(ask(endpoint, stamp) == {"current": True}, "draft recheck: " + site)
    for changes, label in [
        ({"version": version - 1}, "stale handoff"),
        ({"incoming_version": "0" * 64}, "edited inbound"),
        ({"sources": [{**stamp["sources"][0], "version": "0" * 64}]}, "expired policy"),
    ]:
        require(
            expect_status(
                lambda changes=changes: ask(endpoint, {**stamp, **changes}), {409}
            ),
            label + " rejected before insertion: " + site,
        )
    require(
        expect_status(lambda: ask(endpoint, stamp, who=viewer), {403, 404}),
        "unbound viewer cannot recheck a preview: " + site,
    )
    require(
        ask(thread + "/memory")["version"] == version,
        "preview and recheck never edit the case: " + site,
    )


def prepare_handoffs(run_dir, origin, sign_in, api, write_private):
    """Seed only new, named loopback fixtures. Never replace an existing handoff."""
    marker = run_dir / "case-memory-ready"
    if marker.exists() or not (run_dir / "amazon-demo-ready").exists():
        return
    bindings = json.loads((run_dir / "bindings.json").read_text())["bindings"]
    demo = {item["id"]: item for item in bindings if item.get("amazon")}
    if set(demo) != {"amz-us", "amz-uk"} or not all(
        item["base_url"] == origin
        and item["amazon"]["mode"] == "demo"
        and item["amazon"]["mailbox"].endswith(".example")
        and item["amazon"]["seller_id"].startswith("DEMO_")
        for item in demo.values()
    ):
        return
    operator = sign_in("operator", False)

    def ask(path, body=None):
        return api(
            "support/bindings/" + path,
            body,
            operator["token"],
            operator["active_tenant"]["id"],
        )["data"]

    for slug, buyer, query, tasks in (
        (
            "amz-us",
            "Casey M.",
            "防风外套 换货 运费",
            ["delivery", "packaging", "return_fee"],
        ),
        ("amz-uk", "Jamie S.", "台灯 首次换货 上门取件", ["packaging", "follow_up"]),
    ):
        base = slug + "/conversations"
        rows = ask(base + "?scope=all&status=open")["conversations"]
        chat = next(
            (r for r in rows if r["customer"] == buyer and r.get("can_draft")), None
        )
        if chat is None:
            continue
        path = base + "/" + str(chat["id"])
        memory = ask(path + "/memory")
        if memory["version"] != 0:
            continue
        hits = ask(path + "/search", {"query": query})
        if not hits:
            raise RuntimeError("示例政策未就绪，请检查本机嵌入服务与知识索引。")
        source = ask(path + "/sources/" + hits[0]["chunk_id"])
        edits = [{"action": "topic", "key": "exchange"}]
        edits.extend({"action": "pending", "key": key} for key in tasks)
        if slug == "amz-us":
            edits.append({"action": "done", "key": "delivery"})
        edits.append(
            {
                "action": "pin",
                "key": source["chunk_id"],
                "source_version": source["version"],
            }
        )
        for edit in edits:
            memory = ask(
                path + "/memory",
                {**edit, "revision": memory["revision"], "version": memory["version"]},
            )
        ask(path + "/amazon/order", {"revision": memory["revision"]})
    write_private(marker, "ready")


def prepare_shared_policy(run_dir, origin, sign_in, api, write_private):
    """Two original synthetic website tickets share a product guide, not a customer."""
    marker = run_dir / "policy-links-ready"
    if marker.exists() or not (run_dir / "case-memory-ready").exists():
        return
    doc = json.loads((run_dir / "bindings.json").read_text())
    website = next((b for b in doc["bindings"] if b["id"] == "outdoor"), None)
    if not website or website.get("amazon") or website["base_url"] != origin:
        return
    operator = sign_in("operator", False)

    def ask(path, body=None):
        return api(
            "support/bindings/outdoor/conversations" + path,
            body,
            operator["token"],
            operator["active_tenant"]["id"],
        )["data"]

    samples = {
        "林小满": (
            "买的防风外套有点大，想从 L 换成 M。只试穿了一次，怎么申请？寄回运费谁承担？",
            "exchange",
        ),
        "南风": ("这款防风衣能防小雨吗？", "product"),
    }
    for chat in ask("?scope=me&status=open")["conversations"]:
        if chat["customer"] not in samples or not chat["can_reply"]:
            continue
        path = "/" + str(chat["id"])
        message, topic = samples[chat["customer"]]
        public = ask(path + "/messages")["messages"]
        if [m["content"] for m in public if m["side"] == "in"] != [message]:
            continue
        state = ask(path + "/memory")
        if state["version"]:
            continue
        hits = ask(path + "/search", {"query": "防风外套 尺码 面料 防泼水"})
        ref = next((h for h in hits if h["title"] == "山岚系列 · 外套尺码与洗护"), None)
        if not ref:
            continue
        source = ask(path + "/sources/" + ref["chunk_id"])
        for edit in [
            {"action": "topic", "key": topic},
            {
                "action": "pin",
                "key": source["chunk_id"],
                "source_version": source["version"],
            },
        ]:
            state = ask(
                path + "/memory",
                {**edit, "version": state["version"], "revision": state["revision"]},
            )
    write_private(marker, "ready")


def prepare_merchant_demo(run_dir, origin, sign_in, api, write_private):
    """One-time opt-in of the known loopback fixtures, never a live store."""
    marker = run_dir / "merchant-demo-ready"
    if marker.exists() or not (run_dir / "amazon-demo-ready").exists():
        return
    path = run_dir / "bindings.json"
    doc = json.loads(path.read_text())
    targets = {b["id"]: b for b in doc["bindings"] if b.get("amazon")}
    expected = {
        "amz-us": ("DEMO_TRAIL", "trail@support.example"),
        "amz-uk": ("DEMO_LAMP", "lamp@support.example"),
    }
    if set(targets) != set(expected):
        return
    owner = sign_in("operator", False)
    tenant = owner["active_tenant"]["id"]
    uid = owner["user"]["id"]
    for key, b in targets.items():
        store = b["amazon"]
        if (
            b["base_url"] != origin
            or b["tenant_id"] != tenant
            or store["mode"] != "demo"
            or (store["seller_id"], store["mailbox"]) != expected[key]
            or len(b["members"]) != 1
            or b["members"][0]["user_id"] != uid
            or store.get("authorizer_user_id", uid) != uid
        ):
            return
        store["authorizer_user_id"] = uid
        b["members"][0].setdefault("display_name", "林一然")
    write_private(path, doc)

    def connect(suffix="", body=None):
        return api("support/amazon/connections" + suffix, body, owner["token"], tenant)[
            "data"
        ]

    shops = connect()
    if len(shops) != 2 or not all(
        s["mode"] == "demo" and s["binding"] in expected for s in shops
    ):
        raise RuntimeError("本机店铺授权示例未就绪，请确认已同步构建服务端。")
    for shop in shops:
        # Never reconnect or re-enable a store that a human has paused.
        if shop["version"] != "none":
            continue
        base = "/" + shop["binding"] + "/"
        linked = connect(base + "start", {"version": "none"})["connection"]
        connect(
            base + "seats",
            {"version": linked["version"], "seats": [linked["seats"][0]["key"]]},
        )
    write_private(marker, "ready")
