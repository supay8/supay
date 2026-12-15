#!/usr/bin/env sh
# Called after successful migrations and before enabling email in the API.
set -eu
: "${PROJECT_ID:?PROJECT_ID is required}"
: "${REGION:?REGION is required}"
: "${APPLY_GCP:?Set APPLY_GCP=yes to deploy email}"
: "${MANIFEST_DIR:?MANIFEST_DIR is required}"
[ "$APPLY_GCP" = yes ] || { printf 'Set APPLY_GCP=yes\n' >&2; exit 1; }

gcloud run services replace "$MANIFEST_DIR/email-worker.yaml" --project "$PROJECT_ID" --region "$REGION"
# Do not preserve accidental public invoker bindings from an earlier deployment.
public_members=$(gcloud run services get-iam-policy supay-email-worker --project "$PROJECT_ID" --region "$REGION" --format=json | python3 -c '
import json,sys
for binding in json.load(sys.stdin).get("bindings",[]):
    if binding.get("role") == "roles/run.invoker":
        for member in binding.get("members",[]):
            if member in ("allUsers", "allAuthenticatedUsers"):
                print(member)
')
for member in $public_members; do
  gcloud run services remove-iam-policy-binding supay-email-worker --member "$member" --role roles/run.invoker --project "$PROJECT_ID" --region "$REGION" >/dev/null
done
gcloud run services add-iam-policy-binding supay-email-worker \
  --member "serviceAccount:supay-email-tasks@$PROJECT_ID.iam.gserviceaccount.com" \
  --role roles/run.invoker --project "$PROJECT_ID" --region "$REGION" >/dev/null

actual_url=$(gcloud run services describe supay-email-worker --project "$PROJECT_ID" --region "$REGION" --format='value(status.url)')
python3 - "$MANIFEST_DIR/email-worker.yaml" "$actual_url" <<'PY'
import sys,yaml
worker=yaml.safe_load(open(sys.argv[1]))
env=worker['spec']['template']['spec']['containers'][0]['env']
expected=next(item['value'] for item in env if item['name']=='EMAIL_WORKER_URL')
if expected.rstrip('/') != sys.argv[2].rstrip('/'):
    raise SystemExit('EMAIL_WORKER_URL must match the deployed worker run.app URL; re-render before enabling the API')
PY

gcloud run jobs replace "$MANIFEST_DIR/email-dispatcher-job.yaml" --project "$PROJECT_ID" --region "$REGION"
gcloud run jobs add-iam-policy-binding supay-email-dispatcher \
  --member "serviceAccount:supay-scheduler@$PROJECT_ID.iam.gserviceaccount.com" \
  --role roles/run.invoker --project "$PROJECT_ID" --region "$REGION" >/dev/null
if gcloud scheduler jobs describe supay-email-dispatcher --location "$REGION" --project "$PROJECT_ID" >/dev/null 2>&1; then
  scheduler_action=update
else
  scheduler_action=create
fi
gcloud scheduler jobs "$scheduler_action" http supay-email-dispatcher --location "$REGION" --project "$PROJECT_ID" \
  --schedule='* * * * *' --time-zone=UTC --http-method=POST \
  --uri="https://run.googleapis.com/v2/projects/$PROJECT_ID/locations/$REGION/jobs/supay-email-dispatcher:run" \
  --oauth-service-account-email="supay-scheduler@$PROJECT_ID.iam.gserviceaccount.com" \
  --message-body='{}'
# Updating a previously paused schedule does not necessarily resume it.
if [ "$(gcloud scheduler jobs describe supay-email-dispatcher --location "$REGION" --project "$PROJECT_ID" --format='value(state)')" = PAUSED ]; then
  gcloud scheduler jobs resume supay-email-dispatcher --location "$REGION" --project "$PROJECT_ID"
fi
