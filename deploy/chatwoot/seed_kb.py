"""Deterministic lab knowledge; takes an authenticated API helper, never stores user messages."""

import time

DEMOS = {
    "outdoor": (
        "青岚户外 · 售后知识",
        [
            (
                "防风外套换货与运费说明",
                "换货条件：签收后 7 天内，仅试穿、未水洗，吊牌和包装完整，不影响二次销售的防风外套可申请换货。\n\n申请方式：在「我的订单」里选择「申请售后」「换货」，填写新尺码，审核通过后按提示寄回。尺码不合适等个人原因换货，寄回运费由买家承担，换出商品的运费由店铺承担。质量问题请提交照片核实。",
            ),
            (
                "山岚系列 · 外套尺码与洗护",
                "山岚轻量防风外套为宽松版型。M 码胸围 112 厘米，衣长 68 厘米；L 码胸围 116 厘米，衣长 70 厘米。成衣平铺测量可能有 1–2 厘米误差。防泼水面料可以应对短时小雨，不适合持续强降雨。建议冷水手洗、自然晾干。",
            ),
            (
                "物流配送与发票",
                "常规现货通常在付款后 48 小时内发出。发货后杭州等江浙沪地区通常 1 至 2 天送达，时效以实际物流为准。需要电子发票时，可在订单完成后进入「我的订单」申请开票。",
            ),
        ],
    ),
    "light": (
        "栖木家居 · 售后知识",
        [
            (
                "月白台灯换货服务",
                "月白台灯未安装、未通电，包装及配件完整，签收后 7 天内可申请换货。首次换货可预约店铺指定的免费上门取件服务，寄回运费由店铺承担，请保留灯罩与底座的保护包装。",
            ),
            (
                "灯具包装与配送",
                "灯具从佛山仓发出，灯罩和底座使用分层防震包装。签收时如发现外箱破损请先拍照留存，再联系在线客服。",
            ),
        ],
    ),
}


def provision(api):
    name = "wk-bge-small-zh:latest"

    def lookup():
        return next(
            (x for x in (api("models").get("data") or []) if x["name"] == name and x["type"] == "Embedding"),
            None,
        )

    model = lookup()
    if not model:
        model = api(
            "models",
            {
                "name": name,
                "type": "Embedding",
                "source": "local",
                "parameters": {"embedding_parameters": {"dimension": 512, "truncate_prompt_tokens": 512}},
            },
        )["data"]
    for _ in range(30):
        if model["status"] == "active":
            break
        time.sleep(1)
        model = lookup()
    if model["status"] != "active":
        raise RuntimeError("Local embedding model did not become active.")
    kbs = api("knowledge-bases").get("data") or []
    ids = {}
    for key, (title, docs) in DEMOS.items():
        kb = next((x for x in kbs if x["name"] == title), None)
        if not kb:
            kb = api(
                "knowledge-bases",
                {
                    "name": title,
                    "type": "document",
                    "embedding_model_id": model["id"],
                    "indexing_strategy": {"vector_enabled": True, "keyword_enabled": True},
                },
            )["data"]
        ids[key] = kb["id"]
        path = "knowledge-bases/" + kb["id"] + "/knowledge"
        known = api(path + "?page=1&page_size=50").get("data") or []
        if isinstance(known, dict):
            known = known.get("data") or known.get("items") or []
        for doc, text in docs:
            if not any(x.get("title") == doc for x in known):
                api(path + "/manual", {"title": doc, "content": text, "status": "publish"})
    return ids
