#!/bin/sh
# Builds the shop-api demo repository the screens in this directory show.
# Usage: docs/screens/demo-repo.sh <empty-dir>
set -eu
dir=${1:?usage: demo-repo.sh <empty-dir>}
mkdir -p "$dir" && cd "$dir"
git init -q -b main
git config user.name demo && git config user.email demo@example.com

email() { echo "$(echo "$1" | tr 'A-Z' 'a-z')@example.com"; }

# commit <author> <date> <file> <message>: appends a line to file and commits.
commit() {
  mkdir -p "$(dirname "$3")"
  echo "// $4" >> "$3"
  git add "$3"
  GIT_AUTHOR_NAME=$1 GIT_AUTHOR_EMAIL=$(email "$1") GIT_COMMITTER_NAME=$1 GIT_COMMITTER_EMAIL=$(email "$1") \
    GIT_AUTHOR_DATE="$2" GIT_COMMITTER_DATE="$2" git commit -q -m "$4"
}

# merge <author> <date> <branch>
merge() {
  GIT_AUTHOR_NAME=$1 GIT_AUTHOR_EMAIL=$(email "$1") GIT_COMMITTER_NAME=$1 GIT_COMMITTER_EMAIL=$(email "$1") \
    GIT_AUTHOR_DATE="$2" GIT_COMMITTER_DATE="$2" git merge -q --no-ff -m "Merge branch '$3'" "$3"
}

commit Alice "2026-09-01T09:12:00+02:00" README.md        "Initial project skeleton"
commit Alice "2026-09-03T10:40:00+02:00" api/server.go    "Add HTTP server"
commit Bob   "2026-09-08T14:05:00+02:00" db/schema.sql    "Add orders schema"
git tag v0.1.0

git checkout -q -b feature/payments
commit Carol "2026-09-15T11:20:00+01:00" payments/client.go "Add payment provider client"
git checkout -q main
commit Bob   "2026-09-16T16:30:00+02:00" db/schema.sql    "Index orders by customer"
git checkout -q -b fix/auth
git checkout -q feature/payments
commit Carol "2026-09-18T15:45:00+01:00" payments/webhook.go "Retry failed payment webhooks"
git checkout -q fix/auth
commit Dave  "2026-09-20T21:10:00-04:00" api/auth.go      "Fix token expiry check"
git checkout -q main
merge Alice "2026-09-22T09:30:00+02:00" fix/auth
merge Alice "2026-09-25T10:00:00+02:00" feature/payments
git tag v0.2.0

git checkout -q -b feature/web-checkout
commit Erin  "2026-10-02T13:15:00+02:00" web/checkout.ts  "Add checkout page"
git checkout -q main
commit Bob   "2026-10-05T17:50:00+02:00" db/migrate.go    "Add migration runner"
git checkout -q feature/web-checkout
commit Erin  "2026-10-06T11:00:00+02:00" web/card.ts      "Validate card form"
git checkout -q main
commit Alice "2026-10-09T08:45:00+02:00" api/server.go    "Add request logging"
git checkout -q feature/web-checkout
commit Erin  "2026-10-12T14:30:00+02:00" web/summary.ts   "Show order summary"
git checkout -q main
merge Alice "2026-10-14T10:20:00+02:00" feature/web-checkout
git tag v0.3.0

commit Dave  "2026-11-02T19:05:00-05:00" api/keys.go      "Rotate signing keys"
git checkout -q -b feature/refunds
commit Carol "2026-11-17T10:10:00+01:00" api/refunds.go   "Add refund endpoint"
git checkout -q main
commit Bob   "2026-11-24T15:25:00+01:00" db/refunds.sql   "Add refunds table"
