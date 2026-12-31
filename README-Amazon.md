# Amazon seller helpdesk for multiple stores

[Isle Desk](README.en.md) · [中文接入教程](README-Amazon.zh-CN.md) · [Try the US and UK inboxes](https://kriswuli006.github.io/ecommerce-helpdesk/en/amazon-seller-support/) · [Seller authorization](README-Seller-Access.md) · [Handoff demo](https://kriswuli006.github.io/ecommerce-helpdesk/en/case-memory/)

An agent can triage buyer emails across stores without mixing up order checks or return policies. A US jacket exchange and a UK lamp pickup use different inboxes, authorized knowledge bases and seller credentials.

![Open email conversations by Amazon site, owner and internal deadline](docs/public/showcase/amazon-queue.png)

## What the integration does

| Step | Data source | Boundary |
| --- | --- | --- |
| Receive | One approved mailbox per seller and marketplace connected to a [Chatwoot email inbox](https://www.chatwoot.com/hc/user-guide/articles/1677843043-how-to-setup-an-email-channel) | Only mail actually delivered to the inbox. Not a complete copy of Seller Central. |
| Check | An explicit read through [Orders 2026-01-01](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/orders-api-model/orders_2026-01-01.json) | The server extracts the order number. No buyer, address or payment data groups. No order updates. |
| Reply | Review the source, edit and copy a draft, then reply manually in the correct Seller Central account or a permitted mail client | Resolving a thread here is not a reply on Amazon. No automatic sending. |

The [Messaging API](https://developer-docs.amazon.com/sp-api/docs/messaging-api) exposes order-specific actions. The [newer messaging model](https://github.com/amzn/selling-partner-api-models/blob/036245af936731d2e4157d04ad1af93671988b69/models/messaging-api-model/messaging_2026-04-20.json) covers automated response settings, not general inbound message history. See the [inbound messages discussion](https://github.com/amzn/selling-partner-api-models/discussions/5258). Check [email client access](https://sellercentral.amazon.com/help/hub/reference/external/G200383320) and [permitted addresses](https://sellercentral.amazon.com/gp/help/external/G201054220?locale=en-US) for the marketplace.

## Run a demo without a seller account

Use [Quick start](README.en.md#quick-start), then sign in as the primary operator at the [local Amazon queue](http://127.0.0.1:18185/platform/amazon).

1. Choose **Mine**. Check Casey's order in the US inbox: suffix 1001, FBM, one unit. Check Jamie's in the UK inbox: suffix 2002, FBA, two units. One order number appears in the subject, the other in the body.
2. Open **Case memory**, switch between Process and Assets, inspect a policy and click **Resume research**. Revalidated sources are distinct from new candidates.
3. Compose a draft. Only **Copy draft** is available. A website reply endpoint cannot send to this inbox.
4. Run `python3 -B deploy/chatwoot/lab.py verify`. This records mock order checks locally without sending messages to the channel.

The lab delivers synthetic MIME twice per Message-ID through a real CE mail processor. External IMAP and SMTP are disabled. The two orders are fixtures. The live client has isolated contract tests, not a production seller certification. Only loaded open conversations count. The internal reminder defaults to 24 hours from `waiting_since`; four hours or less is urgent. This is not an Amazon performance metric.

![Order check and store-scoped evidence with a draft-only editor](docs/public/showcase/amazon-order.png)

## Connect an existing service

Do not run lab seeds against your own customer database.

1. Verify store-specific notifications and reply permissions. Route a test email to exactly one channel. If forwarding obscures the seller or marketplace, fix routing first.
2. Create an Email inbox per address. Use IMAP or forwarding. The email address must match the upstream inbox record. Disable unreviewed autoresponders, surveys and external delivery rules. Give each agent explicit channel access.
3. Copy the [two-store binding example](deploy/chatwoot/bindings.amazon.example.json) **outside the checkout**. Replace every placeholder, including workspace, agent, mailbox, seller, marketplace and knowledge IDs. Point `WEKNORA_CHATWOOT_CONFIG` at the private bindings file and place each agent's personal `*.token` alongside it.
4. Start with `mode: inbox`. Set `reply: false`, `amazon_review: true` for reviewers and `manage: true` for claiming and internal status changes. A Viewer remains read-only. Each mailbox and seller/marketplace pair must be unique. The same seller cannot span workspaces.
5. For read-only order checks, complete [seller authorization](https://developer-docs.amazon.com/sp-api/docs/self-authorization) or your public app's consent flow. Provision the necessary roles and verify the merchant during authorization. A seller label in a file cannot establish token ownership. Create a private file such as `trail-us.amazon.json` next to the binding, mode `0600`:

~~~json
{
  "seller_id": "SELLER_A",
  "marketplace_ids": ["ATVPDKIKX0DER"],
  "client_id": "REPLACE_ON_SERVER",
  "client_secret": "REPLACE_ON_SERVER",
  "refresh_token": "REPLACE_ON_SERVER"
}
~~~

Set `amazon.mode` to `sp-api` and `amazon.credentials_file` to this file name. The optional `include_actions: true` reads supported order actions only. The client checks the provisioned merchant and marketplace, returned order ID, sales channel and marketplace. See [supported sites](internal/amazon/config.go).

## Acceptance before going live

Check one known order per store, verify incoming coverage and deduplication, compare ASINs and fulfillment to Seller Central, then exercise ambiguity, wrong marketplace and revoked access. An order number in an email is not proof of buyer identity. If there is no unique incoming candidate on the latest page, check the seller portal. Confirm any manual reply there before resolving the internal thread. Disabling credentials must not produce a fixture response.

[Buyer message ingestion research](docs/isle/amazon-message-ingestion.md) · [Amazon samples](https://github.com/amzn/selling-partner-api-samples) · [Order tests](internal/amazon/client_test.go) · [Inbox access tests](internal/support/amazon_test.go) · [Design](docs/isle/SDD-2.1.md)
