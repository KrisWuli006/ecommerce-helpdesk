#!/usr/bin/env bash
# Local quality gate. This script never sends a customer message.
set -euo pipefail
cd "$(dirname "$0")/../.."
flags=(-tags sqlite_fts5 -ldflags="-X google.golang.org/protobuf/reflect/protoregistry.conflictPolicy=warn")
go test -short -count=1 "${flags[@]}" ./internal/support ./internal/amazon ./internal/portal ./internal/router ./internal/middleware ./internal/container ./cmd/portal ./frontend/product
go test -race -count=1 -tags sqlite_fts5 ./internal/support ./internal/amazon ./internal/portal
go vet -tags sqlite_fts5 ./cmd/portal ./internal/support ./internal/amazon ./internal/portal
node --check internal/portal/site/desk.js
(
  cd frontend
  npm run type-check
  npm test -- src/views/support/*.test.ts src/views/support/*.test.mjs src/product/*.test.ts src/views/auth/*.test.* \
    src/components/NewUserGuide.test.ts src/components/menu.batch-delete.test.ts \
    src/views/knowledge/KnowledgeBaseListRecentsCount.test.ts src/views/creatChat/creatChat.test.mjs \
    src/assets/theme/styleGuard.test.mjs
  npm run check-i18n
)
if command -v ruff >/dev/null; then ruff check deploy/chatwoot/*.py; fi
echo 'Desk checks passed.'
