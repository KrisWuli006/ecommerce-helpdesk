# Amazon seller authorization and delegated customer support

[Interactive consent demo](https://kriswuli006.github.io/ecommerce-helpdesk/en/amazon-seller-authorization/) · [中文部署指南](README-Seller-Access.zh-CN.md) · [Email and order setup](README-Amazon.md)

The merchant signs in on Amazon, not in an agent's browser. A connection lets Isle Desk check the authorized marketplace. It does not create Seller Central logins or grant agents automatic access to the buyer inbox.

## Merchant checklist

1. Sign into the designated Isle Desk workspace and open `/platform/amazon/connections`. Select a store. The account must be an active Contributor or higher and the configured authorizer for this binding.
2. Check the marketplace and masked seller ID. Choose **Authorize on Amazon**. Review the application on the official regional Seller Central page and complete authentication there.
3. Verify the returned store name, site, currency and language. A new grant has **zero agents**. Choose the provisioned staff who may access this inbox, review their permissions, and save.
4. Agents sign into Isle Desk with their own identities. Mail delivery and SP-API authorization are separate. Reply manually via an authorized Seller Central user or a permitted email client. This product does not request an Amazon password, one-time code or login session.
5. Pause the team to remove local inbox access but retain the grant. Disconnect to erase the local authorization and delegated access. The merchant must also disable authorization under **Manage Your Apps** on Amazon and revoke any separate forwarding, channel or staff access. See [Amazon revocation](https://developer-docs.amazon/sp-api/docs/revoke-authorizations).

## Deployment

Use a registered SP-API application appropriate for other sellers. A private self-authorization is not a merchant onboarding workflow. Configure [website authorization](https://developer-docs.amazon/sp-api/docs/website-authorization-workflow), using the exact registered origin and paths below. This implementation starts from an authenticated workspace.

| Setting | Example |
| --- | --- |
| Public origin | `https://desk.example.org` |
| Login URI | `https://desk.example.org/api/v1/support/amazon/oauth/login` |
| Default redirect URI | `https://desk.example.org/api/v1/support/amazon/oauth/callback` |

- Mount [the binding example](deploy/chatwoot/bindings.amazon-oauth.example.json) outside the repository. Set `WEKNORA_CHATWOOT_CONFIG` to the private file. Enter verified seller and marketplace IDs, the designated workspace user, channel, mailbox, KB and per-agent mappings. Use a dedicated workspace per business. `mode: oauth` has no static credentials file; `reply` must be false.
- Set `ISLE_AMAZON_OAUTH_CONFIG` to a server-only 0600 JSON file containing `application_id`, `client_id`, `client_secret`, `public_origin` and `draft` (boolean). Set draft false for the published application. Inject a separate, stable Base64-encoded 32-byte random key as `ISLE_AMAZON_GRANT_KEY` from a managed secret store. Never log or publish these values.
- Use HTTPS, preserve the original Host and keep the SPA and callback on one origin. Exclude callback query strings, cookies and bodies from proxy, analytics and tracing logs. Do not use GitHub Pages as a redirect service. Migrate SQLite through 66 or PostgreSQL through 153.
- Keep the same browser, workspace and user throughout the flow. Grant state is single use. Recheck the store after any change. Revocation is detected on explicit verification or token refresh, not by a live event feed.
- Try the [local merchant screen](http://127.0.0.1:18185/platform/amazon/connections) after [Quick start](README.en.md#quick-start). The lab uses two synthetic profiles and never connects to Amazon. Pause the UK inbox, confirm only US remains, then reconnect and reselect the agent. Restore both before running local acceptance.

[Seller API model](https://github.com/amzn/selling-partner-api-models/blob/main/models/sellers-api-model/sellers.json) · [Authorization tests](internal/amazon/authorization_test.go) · [Delegation tests](internal/support/merchant_test.go)
