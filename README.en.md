# Open-Source Ecommerce Helpdesk · Isle Desk

Maintained by [kris](https://github.com/KrisWuli006) · [简体中文](README.md) · [Interactive tour](https://kriswuli006.github.io/ecommerce-helpdesk/en/) · [Quick start](#quick-start) · [Screenshots](#screenshots) · [Credits](#credits)

[Try the triage desk](https://kriswuli006.github.io/ecommerce-helpdesk/en/support-operations/) · [Download the offline demo](https://kriswuli006.github.io/ecommerce-helpdesk/isle-desk-demo.zip) · [Try seller access](https://kriswuli006.github.io/ecommerce-helpdesk/en/amazon-seller-authorization/) · [Amazon seller demo](https://kriswuli006.github.io/ecommerce-helpdesk/en/amazon-seller-support/) · [Case memory demo](https://kriswuli006.github.io/ecommerce-helpdesk/en/case-memory/) · [Connect Amazon mail and orders](README-Amazon.md) · [Seller authorization and agent access](README-Seller-Access.md) · [Product research and design](docs/isle/SDD-2.4-paid-feature-fusion.md) · [Commercial ops SDD](docs/isle/SDD-2.5-commercial-ops.md)

Isle Desk is a self-hosted ecommerce helpdesk with a shared inbox, store-scoped knowledge retrieval (RAG) and persistent case handoffs. Agents can send website replies directly. Amazon buyer emails use a separate, draft-only workflow.

**Who pays for return shipping?** One store charges the buyer. Another offers the first pickup for free. Isle Desk brings a shared support inbox, the right store's knowledge base and the original policy into one view. The agent checks the terms, edits a draft and explicitly sends it.

[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)](go.mod)
[![Vue](https://img.shields.io/badge/Vue-3-42B883?logo=vuedotjs&logoColor=white)](frontend/package.json)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](deploy/chatwoot/compose.yml)
[![License](https://img.shields.io/badge/License-MIT-4058D9)](LICENSE)
[![Pages](https://github.com/KrisWuli006/ecommerce-helpdesk/actions/workflows/pages.yml/badge.svg)](https://github.com/KrisWuli006/ecommerce-helpdesk/actions/workflows/pages.yml)

![Store inbox, active conversation and highlighted source results](docs/public/showcase/knowledge.png)

<details>
<summary><strong>Sign in, start a private chat and browse knowledge bases</strong></summary>

![Sign in](docs/public/showcase/login.png)

Personal chat and support conversations have separate histories. Agents can look up existing knowledge without starting a model conversation.

![New chat with a direct link to knowledge search](docs/public/showcase/ask.png)

![Two stores with independent libraries](docs/public/showcase/library.png)

</details>

## 2.4 · From queue to draft

[Try the triage desk](https://kriswuli006.github.io/ecommerce-helpdesk/en/support-operations/). Choose **Urgent returns**, then Casey. Add two missing checks without changing the verified delivery date. Open the bilingual draft, simulate a policy change and try to insert it. The older version is blocked without erasing your edits. The six fictional cases reset on reload.

The installed app filters by store, owner, deadline, topic and handoff progress. Save private or store-wide views. Select a workload count to see the underlying cases. Internal targets do not measure marketplace performance.

![Workload by store, deadlines, ownership and pending checks](docs/public/showcase/store-workload.png)

<details>
<summary><strong>See the playbook and bilingual draft in the installed app</strong></summary>

Preview the missing checks before applying a playbook. Completed or removed items are preserved, and concurrent edits invalidate the preview.

![Preview the exchange checklist before adding a stock check](docs/public/showcase/case-playbook.png)

Before insertion, the app checks access, the incoming message, handoff and source versions. Local rules are the default. A generative model requires an explicit [store-level configuration](deploy/chatwoot/README.md). Review still requires human judgment.

![Compare a draft with its translation, supporting policy and pending checks](docs/public/showcase/draft-review.png)

</details>

## Commercial operations

This release adds workflow playbooks and a **Next case** action. Agents preview handoff checks and enter the most urgent loaded case without auto-claiming, checking an order, sending a message or changing an order. See the [commercial operations SDD](docs/isle/SDD-2.5-commercial-ops.md) for the product comparison and next tranche.

## Amazon multi-store inbox and handoffs

Triage US and UK emails by internal deadline, site or owner. Opening the queue never queries orders in bulk. The lab uses real email ingestion and synthetic orders. Live checks require seller authorization.

![Amazon seller email inbox across marketplaces](docs/public/showcase/amazon-queue.png)

The merchant signs in on Amazon, verifies the returned store and chooses the agents. Staff do not receive the seller password or login cookie.

**Where do incoming questions come from?** Add a dedicated store mailbox to Buyer Messages in Seller Central notification preferences. Route it to one inbox through IMAP or forwarding. Order access alone does not import buyer messages. Try a follow-up or duplicate in the demo, or run `python3 -B deploy/chatwoot/lab.py verify-mail` for the isolated mail transport checks.

![Merchant consent, store verification and agent delegation](docs/public/showcase/amazon-access.png)

### What did the previous agent check?

The process graph shows unfinished checks. The asset graph links the store, past order check and source policy. Resume research rechecks policy versions before looking up the remaining conditions.

Select a policy in the installed app and open **Related cases** to find your other conversations in that store that cited the same source. A changed version is flagged for review. To explore the static examples offline, unzip the demo and open `index.html`.

![A handoff links open tasks to the current store policy](docs/public/showcase/case-process.png)

<details>
<summary><strong>See case assets, retrieval and the order card</strong></summary>

![Store, owner and policy anchors](docs/public/showcase/case-assets.png)

![Revalidated sources and fresh retrieval candidates](docs/public/showcase/case-recall.png)

![Amazon order summary and draft-only editor](docs/public/showcase/amazon-order.png)

</details>

## One question, two policies

| Store | Check first | Example return policy |
| --- | --- | --- |
| Outdoor apparel | Within seven days; tried on only, unwashed with packaging and tags intact | For a size exchange the buyer pays return shipping. The store ships the replacement |
| Home lighting | Within seven days; first exchange, lamp neither installed nor powered, all parts present | The store pays for an eligible return via its designated pickup service |

[Try both stores](https://kriswuli006.github.io/ecommerce-helpdesk/en/#try) · [Inspect the sample documents](deploy/chatwoot/seed_kb.py) · [Open the offline screenshot deck](https://kriswuli006.github.io/ecommerce-helpdesk/isle-desk-tour.html)

The tour runs entirely in your browser with fictional records. The screenshots show the real application, not a design mockup. For a live two-way conversation, run the local stack below.

## What you can do

| Area | Behavior |
| --- | --- |
| **Shared inbox** | Switch stores, claim a conversation, filter loaded conversations by waiting status, resolve and reopen |
| **Retrieval and source review** | Select a customer's question, edit the query, search only allowed libraries and open the source at the relevant passage |
| **Quick replies** | Search inbox-approved responses using `/`. Insert the selected text at the cursor without sending it |
| **Delivery safeguards** | Recheck the conversation revision and owner. Reuse receipts on duplicate requests and hold uncertain submissions for review |
| **Visitor portal** | Send text from desktop or mobile, resume a visit, acknowledge visible messages and end a visit |
| **Self-hosting** | Bind each workspace, agent and inbox explicitly. Keep channel credentials out of the browser and reply text out of the operations ledger |

## Quick start

On macOS or Linux, install Git, Python 3.11+, [uv](https://docs.astral.sh/uv/), curl, Node.js 22.16+, Go 1.26+, a C compiler and Docker Compose v2. Start Docker. The first run downloads dependencies, images and a local Chinese embedding model. No paid LLM key is required for sample retrieval or manual replies.

~~~bash
git clone https://github.com/KrisWuli006/ecommerce-helpdesk.git
cd ecommerce-helpdesk
python3 -B deploy/chatwoot/lab.py start
python3 -B deploy/chatwoot/lab.py account
~~~

1. Open the [agent inbox](http://127.0.0.1:18185/platform/support) and sign in with the operator account printed in the terminal.
2. In a second tab, open the [visitor portal](http://127.0.0.1:18187/). Ask “防风外套换小一码，寄回运费谁出？” (Who pays return shipping for a smaller size?).
3. In the outdoor store, open **Unassigned** and claim the conversation. Look up the policy, view its source, insert an excerpt and edit it. Click **Send reply** to submit.
4. Check the visitor tab. Switch the agent to the lighting store and compare the answer to the same question.

~~~bash
# Local checks record mock order verifications. No messages are sent.
python3 -B deploy/chatwoot/lab.py verify
# 13 isolated mail transport and follow-up threading checks (rolled back).
python3 -B deploy/chatwoot/lab.py verify-mail
# Stop the demo while retaining its data and local accounts.
python3 -B deploy/chatwoot/lab.py stop
~~~

This is a loopback-only demo, not a public production configuration. Never run the sample seed scripts on an existing business database. For existing installations see [the integration guide](deploy/chatwoot/README.md). The upstream root Compose stack is not the launcher for this demo.

To try handoff memory, open the [local Amazon queue](http://127.0.0.1:18185/platform/amazon) as the operator. Choose Casey, then Check order → Case memory → Resume research. Change a task and refresh to see it restored.

## Screenshots

### 01 · A website conversation

A shopper can use a suggested question or type one. A suggestion only fills the editor. The visitor can resume a conversation in the same browser.

![A visitor receives the agent's reply](docs/public/showcase/guest.png)

<details>
<summary><strong>See the matching agent-side receipt</strong></summary>

![The same conversation in the inbox](docs/public/showcase/chat.png)

The desk distinguishes submission, delivery and read receipts. Private notes are not projected into the customer-visible timeline.

</details>

### 02 · Verify the source

Review the exact wording alongside the customer conversation. Edit a query before submitting it, and confirm the store before inserting text.

![Native source viewer highlights the relevant passage](docs/public/showcase/native.png)

<details>
<summary><strong>Inspect the excerpt before inserting it</strong></summary>

![Source excerpt shown next to the conversation](docs/public/showcase/excerpt.png)

The excerpt goes into the editor at the cursor. Drafts remain in memory for the active browser tab.

</details>

### 03 · Keyboard and quick replies

Type <kbd>/</kbd> at the beginning of a line. Filter by name or shortcode, then use the arrow keys and Enter to insert a reply. Only the explicit send button submits an agent response.

![Quick replies filtered for this store and agent](docs/public/showcase/quick.png)

<details>
<summary><strong>Shortcuts and dark mode</strong></summary>

<kbd>J</kbd> / <kbd>K</kbd> switch conversations, <kbd>R</kbd> focuses the reply editor, <kbd>B</kbd> opens knowledge and <kbd>?</kbd> shows shortcuts.

![Keyboard reference](docs/public/showcase/keys.png)

![Dark theme](docs/public/showcase/dark.png)

</details>

### 04 · Mobile views

<p align="center">
  <img src="docs/public/showcase/operator-list.png" width="30%" alt="Mobile inbox" />
  <img src="docs/public/showcase/operator-phone.png" width="30%" alt="Mobile agent" />
  <img src="docs/public/showcase/guest-phone.png" width="30%" alt="Mobile visitor" />
</p>

<details>
<summary><strong>Mobile sign-in</strong></summary>

<img src="docs/public/showcase/login-phone.png" width="320" alt="Mobile sign-in" />

</details>

## Engineering

- [Desk API](internal/support) · [Visitor service](internal/portal) · [Vue workspace](frontend/src/views/support) · [Brand assets](frontend/product)
- [Deployment](deploy/chatwoot/README.md) · [Sample binding](deploy/chatwoot/bindings.example.json) · [Visitor contract](deploy/chatwoot/PORTAL.md)
- [Verification report](docs/isle/verification.md) · [Quality checks](deploy/chatwoot/check.sh) · [Design decisions](deploy/chatwoot/ITERATION-2.md)

The local test covers two website inboxes, two synthetic email inboxes and five sample documents. It does not certify marketplace channels, order or refund workflows, a generative model, or production capacity.

## Amazon multi-store support

Bind each Amazon seller, marketplace and approved mailbox to one workspace. Isle Desk receives buyer emails through an Email inbox, checks a single order number with the read-only Orders API, and prepares a human-reviewed draft. The final response remains in Seller Central or the approved Amazon email path.

Amazon Messaging API v1 exposes available message actions for an order; it is not a general buyer-message history API. See [Amazon integration](README-Amazon.md), [seller authorization](README-Seller-Access.md), [buyer message ingestion research](docs/isle/amazon-message-ingestion.md), [dual-graph memory design](docs/isle/SDD-2.2-dual-graph-memory.md) and [Amazon multi-store SDD](docs/isle/SDD-2.1.md).

## Credits

Isle Desk builds on [Tencent/WeKnora](https://github.com/Tencent/WeKnora/tree/cab1b56dcb445d89c31da55ede317320efd8750b) and integrates [Chatwoot Community Edition](https://github.com/chatwoot/chatwoot) as a separate API service, tested with CE 4.21.0. This repository adds an agent inbox, a first-party text portal, store-scoped retrieval, a submission ledger and compatible migrations. It does not contain Chatwoot enterprise code.

[License](LICENSE) · [Third-party notices](THIRD_PARTY_NOTICES.md) · [Component notices](frontend/product/OPEN-SOURCE-NOTICES.txt) · [Upstream reference](README.upstream.md)
