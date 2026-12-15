#!/usr/bin/env sh
# Optional Google infrastructure; SMTP/Azure credentials remain in Secret Manager.
set -eu
: "${PROJECT_ID:?PROJECT_ID is required}"
: "${REGION:?REGION is required}"
: "${APPLY_GCP:?Set APPLY_GCP=yes to create email resources}"
[ "$APPLY_GCP" = yes ] || { printf 'Set APPLY_GCP=yes\n' >&2; exit 1; }
[ "$(gcloud config get-value project 2>/dev/null)" = "$PROJECT_ID" ] || { printf 'gcloud project mismatch\n' >&2; exit 1; }

gcloud services enable cloudtasks.googleapis.com cloudscheduler.googleapis.com --project "$PROJECT_ID"
for account in supay-email-worker supay-email-tasks supay-scheduler; do
  if ! gcloud iam service-accounts describe "$account@$PROJECT_ID.iam.gserviceaccount.com" --project "$PROJECT_ID" >/dev/null 2>&1; then
    gcloud iam service-accounts create "$account" --project "$PROJECT_ID"
  fi
done

for secret in supay-smtp-username supay-smtp-password; do
  if ! gcloud secrets describe "$secret" --project "$PROJECT_ID" >/dev/null 2>&1; then
    gcloud secrets create "$secret" --project "$PROJECT_ID" --replication-policy automatic
  fi
done
for secret in supay-database-url supay-r2-account-id supay-r2-access-key-id supay-r2-secret-access-key supay-smtp-username supay-smtp-password; do
  gcloud secrets add-iam-policy-binding "$secret" --project "$PROJECT_ID" \
    --member "serviceAccount:supay-email-worker@$PROJECT_ID.iam.gserviceaccount.com" \
    --role roles/secretmanager.secretAccessor >/dev/null
done

if gcloud tasks queues describe invoice-emails --location "$REGION" --project "$PROJECT_ID" >/dev/null 2>&1; then
  queue_action=update
else
  queue_action=create
fi
gcloud tasks queues "$queue_action" invoice-emails --location "$REGION" --project "$PROJECT_ID" \
  --max-attempts=12 --min-backoff=10s --max-backoff=3600s --max-concurrent-dispatches=20

gcloud projects add-iam-policy-binding "$PROJECT_ID" \
  --member "serviceAccount:supay-runtime@$PROJECT_ID.iam.gserviceaccount.com" \
  --role roles/cloudtasks.enqueuer >/dev/null
project_number=$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')
for caller in "supay-runtime@$PROJECT_ID.iam.gserviceaccount.com" "service-$project_number@gcp-sa-cloudtasks.iam.gserviceaccount.com"; do
  gcloud iam service-accounts add-iam-policy-binding "supay-email-tasks@$PROJECT_ID.iam.gserviceaccount.com" \
    --project "$PROJECT_ID" --member "serviceAccount:$caller" --role roles/iam.serviceAccountUser >/dev/null
done
printf 'Email infrastructure ready. Add enabled versions to the two SMTP secrets before deploying.\n'
