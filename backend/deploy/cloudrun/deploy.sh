#!/usr/bin/env sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

: "${PROJECT_ID:?PROJECT_ID is required}"
: "${REGION:?REGION is required}"
: "${APPLY_GCP:?Set APPLY_GCP=yes to deploy}"
: "${MANIFEST_DIR:=$script_dir/rendered}"
: "${SERVICE_NAME:=supay-api}"

if [ "$APPLY_GCP" != yes ]; then
  printf 'Refusing to deploy unless APPLY_GCP=yes\n' >&2
  exit 1
fi
if [ ! -f "$MANIFEST_DIR/migrate-job.yaml" ] || [ ! -f "$MANIFEST_DIR/service.yaml" ]; then
  printf 'Render and inspect the manifests before deploying\n' >&2
  exit 1
fi

email_enabled=$(python3 - "$MANIFEST_DIR" "$SERVICE_NAME" <<'PY'
import pathlib,sys,yaml
root=pathlib.Path(sys.argv[1])
service=yaml.safe_load((root/'service.yaml').read_text())
if service['metadata']['name'] != sys.argv[2]:
    raise SystemExit('SERVICE_NAME differs from rendered manifest')
container=service['spec']['template']['spec']['containers'][0]
env={item['name']:item.get('value') for item in container['env']}
enabled=env.get('INVOICE_EMAIL_ENABLED')
if enabled not in ('true','false'):
    raise SystemExit('Invalid INVOICE_EMAIL_ENABLED')
if enabled=='true':
    for name in ('email-worker.yaml','email-dispatcher-job.yaml'):
        if not (root/name).is_file():
            raise SystemExit('Missing email manifest: '+name)
print(enabled)
PY
)
export MANIFEST_DIR
"$script_dir/check-gcp.sh"
if [ "$email_enabled" = true ]; then
  "$script_dir/check-email.sh"
fi

gcloud run jobs replace "$MANIFEST_DIR/migrate-job.yaml" \
  --project "$PROJECT_ID" \
  --region "$REGION"
gcloud run jobs execute supay-migrate \
  --project "$PROJECT_ID" \
  --region "$REGION" \
  --wait

if [ "$email_enabled" = true ]; then
  "$script_dir/deploy-email.sh"
fi

gcloud run services replace "$MANIFEST_DIR/service.yaml" \
  --project "$PROJECT_ID" \
  --region "$REGION"

if [ "$email_enabled" = false ] && gcloud scheduler jobs describe supay-email-dispatcher --location "$REGION" --project "$PROJECT_ID" >/dev/null 2>&1; then
  gcloud scheduler jobs pause supay-email-dispatcher --location "$REGION" --project "$PROJECT_ID"
fi

# End-user JWTs/API keys and the provisioning ID token are verified by Go.
# Cloud Run's service-wide invoker gate cannot validate Better Auth tokens.
gcloud run services add-iam-policy-binding "$SERVICE_NAME" \
  --member allUsers --role roles/run.invoker \
  --project "$PROJECT_ID" --region "$REGION" >/dev/null

gcloud run services describe "${SERVICE_NAME:-supay-api}" \
  --project "$PROJECT_ID" \
  --region "$REGION" \
  --format='value(status.url)'
