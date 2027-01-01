"""Local lab checks. No Chatwoot writes; the two mock lookups record local verification markers."""

import json
import sqlite3
from urllib.error import HTTPError

from amazon_lab import check_amazon
from lab import RUN, api, lab_user, status


def require(ok, msg):
    if not ok:
        raise RuntimeError("FAIL: " + msg)
    print("PASS:", msg)


def expect_status(action, codes):
    try:
        action()
    except HTTPError as e:
        return e.code in codes
    return False


def verify():
    status()
    if not (RUN / "lab-ready").is_file():
        raise RuntimeError("Not a seeded local environment.")
    owner = lab_user("operator", False)
    viewer = lab_user("second", False)
    tid = owner["active_tenant"]["id"]
    prefix = "support/bindings"

    def ask(path="", body=None, who=owner):
        return api(prefix + path, body, who["token"], tid)["data"]

    require(expect_status(lambda: api(prefix), {401, 403}), "anonymous request denied")
    boxes = ask()
    require(
        {"outdoor", "light"}.issubset({b["id"] for b in boxes}),
        "operator sees both web inboxes",
    )
    require(
        not any(
            k in json.dumps(boxes)
            for k in ("token", "base_url", "account_id", "agent_id")
        ),
        "server-only credentials and account mapping",
    )
    readboxes = ask(who=viewer)
    require(
        len(readboxes) == 1
        and readboxes[0]["id"] == "outdoor"
        and not readboxes[0]["reply"]
        and not readboxes[0]["manage"],
        "viewer limited to read-only outdoor inbox",
    )
    require(
        expect_status(lambda: ask("/light/conversations", who=viewer), {403, 404}),
        "other inbox not available to viewer",
    )
    require(
        not api(prefix, token=viewer["token"], tenant=viewer["user"]["tenant_id"])[
            "data"
        ],
        "home workspace cannot inherit the selected workspace grants",
    )
    results = {}
    writable = {}
    for slug in ("outdoor", "light"):
        base = "/" + slug + "/conversations"
        rows = []
        for st in ("open", "resolved"):
            r = ask(base + "?scope=all&status=" + st)
            rows.extend(r["conversations"])
        require(len(rows) > 0, "real Chatwoot records: " + slug)
        require("WK_PRIVATE_CANARY" not in str(rows), "no private preview: " + slug)
        if slug == "outdoor":
            row = next(c for c in rows if c["customer"] == "南风")
            history = ask(base + "/" + str(row["id"]) + "/messages", who=viewer)
            require(
                "WK_PRIVATE_CANARY" not in str(history)
                and not history["conversation"]["can_reply"],
                "hidden note and read-only role",
            )
        path = base + "/" + str(rows[0]["id"])
        history = ask(path + "/messages")
        require(
            "messages" in history
            and all(x["side"] in ("in", "out") for x in history["messages"]),
            "public message projection: " + slug,
        )
        require(
            "WK_PRIVATE_CANARY" not in str(history), "hidden note excluded: " + slug
        )
        hits = ask(path + "/search", {"query": "换货运费"})
        expected = "青岚户外" if slug == "outdoor" else "栖木家居"
        require(
            hits and all(x["knowledge_base"].startswith(expected) for x in hits),
            "store-specific retrieval: " + slug,
        )
        source = ask(path + "/sources/" + hits[0]["chunk_id"])
        require(
            source["document_id"] == hits[0]["document_id"]
            and "换货" in source["content"],
            "verified original source: " + slug,
        )
        results[slug] = (path, hits[0]["chunk_id"])
        owner_chat = next((x for x in rows if x["can_reply"]), None)
        require(owner_chat, "store has an open assigned sample: " + slug)
        writable[slug] = base + "/" + str(owner_chat["id"])
        snippets = ask(writable[slug] + "/snippets")
        require(
            len(snippets) == 2
            and all(
                set(s) == {"code", "text"} and s["code"].startswith(slug + "-")
                for s in snippets
            ),
            "agent-visible, store-scoped plain text snippets: " + slug,
        )
    require(
        expect_status(
            lambda: ask(writable["outdoor"] + "/snippets", who=viewer), {403, 404}
        ),
        "read-only user cannot retrieve operator templates",
    )
    from lab import GUEST_URL, WEB_URL, get

    for kind, url in [
        ("agent", WEB_URL + "/platform/support"),
        ("visitor", GUEST_URL + "/"),
    ]:
        page = get(url).decode()
        title = page.split("<title>", 1)[1].split("</title>", 1)[0].lower()
        require(
            "weknora" not in title and "chatwoot" not in title and title.strip(),
            "branded " + kind + " title",
        )
    require(
        b"chatwootSDK" not in get(GUEST_URL + "/")
        and b"/portal/" in get(GUEST_URL + "/desk.js"),
        "website uses the local text client",
    )
    require(
        b"Copyright" in get(GUEST_URL + "/notices.txt"), "open source notices available"
    )
    require(
        expect_status(
            lambda: ask(results["light"][0] + "/sources/" + results["outdoor"][1]),
            {403, 404},
        ),
        "cross-inbox knowledge refused",
    )
    require(
        expect_status(
            lambda: ask(
                results["light"][0].replace("/light/", "/outdoor/") + "/messages"
            ),
            {403, 404},
        ),
        "cross-inbox thread refused",
    )
    with sqlite3.connect((RUN / "weknora.db").as_uri() + "?mode=ro", uri=True) as db:
        cols = [c[1] for c in db.execute("pragma table_info(support_operations)")]
        require(
            "request_id" in cols
            and "body_mac" in cols
            and not set(cols).intersection({"text", "content", "body", "token"}),
            "message ledger does not store reply text",
        )
        memory_cols = {
            c[1] for c in db.execute("pragma table_info(support_case_anchors)")
        }
        require(
            {"scope", "seq", "chunk_id", "digest"}.issubset(memory_cols)
            and memory_cols.isdisjoint(
                {"text", "content", "order_id", "email", "draft", "token"}
            ),
            "handoff schema stores anchors, not text",
        )
        view_cols = {c[1] for c in db.execute("pragma table_info(support_queue_views)")}
        require(
            {"scope", "creator", "visibility", "signature", "handoff", "intent"}
            <= view_cols
            and view_cols.isdisjoint(
                {
                    "name",
                    "search",
                    "draft",
                    "order_id",
                    "customer",
                    "conversation_id",
                    "email",
                }
            ),
            "saved views have structured conditions only",
        )
    merchants = api("support/amazon/connections", None, owner["token"], tid)["data"]
    require(
        len(merchants) == 2
        and all(
            m["mode"] == "demo" and m["profile"]["site"] == m["site"] for m in merchants
        ),
        "demo seller profiles match US and UK",
    )
    require(
        not api("support/amazon/connections", None, viewer["token"], tid)["data"],
        "seller-only surface hidden from viewer",
    )
    require(
        not any(
            f in json.dumps(merchants)
            for f in [
                "client_secret",
                "access_token",
                "refresh_token",
                "mailbox",
                "DEMO_TRAIL",
                "DEMO_LAMP",
                "sealed",
            ]
        ),
        "merchant projection excludes credentials and raw seller IDs",
    )
    require(
        all(
            any(s["active"] for s in m["seats"]) and m["state"] == "delegated"
            for m in merchants
        ),
        "both test inboxes explicitly staffed",
    )
    require(
        expect_status(
            lambda: api(
                "support/amazon/connections/amz-us/disconnect",
                {"version": "none"},
                viewer["token"],
                tid,
            ),
            {403, 404},
        ),
        "viewer cannot change delegated access",
    )
    for shop in merchants:
        require(
            shop["notification_address"].endswith("@support.example"),
            "merchant sees assigned demo route: " + shop["site"],
        )
        route = "/" + shop["binding"] + "/amazon/inbound"
        health = ask(route, {})
        require(
            health["demo"]
            and health["site"] == shop["site"]
            and health["incoming"] >= 1
            and health["newest"] > 0,
            "public inbound email visible: " + shop["site"],
        )
        require(
            set(health)
            <= {
                "site",
                "demo",
                "imap",
                "needs_renewal",
                "forwarding_available",
                "sampled",
                "incoming",
                "newest",
                "probe",
            },
            "no sender or headers in diagnostics: " + shop["site"],
        )
    local = json.loads((RUN / "bindings.json").read_text())
    if any(b.get("copilot_model_id") and b.get("amazon") for b in local["bindings"]):
        raise RuntimeError("本机验收需要使用未配置生成模型的模拟店铺。")
    check_amazon(ask, boxes, viewer, require, expect_status)
    if (RUN / "policy-links-ready").exists():
        path = "/outdoor/conversations"
        threads = {
            r["customer"]: r
            for r in ask(path + "?scope=me&status=open")["conversations"]
            if r["customer"] in ("林小满", "南风")
        }
        if set(threads) == {"林小满", "南风"}:
            start = path + "/" + str(threads["林小满"]["id"])
            memory = ask(start + "/memory")
            guide = next(
                (
                    s
                    for s in memory["evidence"]
                    if s.get("title") == "山岚系列 · 外套尺码与洗护"
                ),
                None,
            )
            if guide:
                query = {
                    "revision": memory["revision"],
                    "version": memory["version"],
                    "slot": guide["key"],
                }
                links = ask(start + "/memory/policy-cases", query)
                require(
                    any(c["conversation_id"] == threads["南风"]["id"] for c in links),
                    "same-store policy backreference",
                )
                require(
                    all(
                        set(c) == {"conversation_id", "status", "at", "state"}
                        for c in links
                    ),
                    "no buyer data in policy backlinks",
                )
                require(
                    expect_status(
                        lambda: ask(start + "/memory/policy-cases", query, who=viewer),
                        {403, 404},
                    ),
                    "viewer cannot enumerate policy backlinks",
                )
    print("本机验收完成；仅记录模拟订单核对时间，没有发送消息或修改渠道会话。")


if __name__ == "__main__":
    verify()
