#!/usr/bin/env sh
set -eu
: "${PROJECT_ID:?PROJECT_ID is required}"
: "${REGION:?REGION is required}"
worker="supay-email-worker@$PROJECT_ID.iam.gserviceaccount.com"
for account in supay-email-worker supay-email-tasks supay-scheduler; do
  gcloud iam service-accounts describe "$account@$PROJECT_ID.iam.gserviceaccount.com" --project "$PROJECT_ID" >/dev/null
done
gcloud tasks queues describe invoice-emails --location "$REGION" --project "$PROJECT_ID" >/dev/null
for secret in supay-database-url supay-r2-account-id supay-r2-access-key-id supay-r2-secret-access-key supay-smtp-username supay-smtp-password; do
  if ! gcloud secrets versions list "$secret" --project "$PROJECT_ID" --filter='state=ENABLED' --limit=1 --format='value(name)' | grep -q .; then
    printf 'Missing enabled email secret: %s\n' "$secret" >&2; exit 1
  fi
  if ! gcloud secrets get-iam-policy "$secret" --project "$PROJECT_ID" \
    --flatten='bindings[].members' \
    --filter="bindings.role=roles/secretmanager.secretAccessor AND bindings.members=serviceAccount:$worker" \
    --format='value(bindings.role)' | grep -q '^roles/secretmanager.secretAccessor$'; then
    printf 'Email worker lacks secret access: %s\n' "$secret" >&2; exit 1
  fi
done
printf 'Email preflight passed.\n'
