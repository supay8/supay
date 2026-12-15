#!/usr/bin/env sh
set -eu

script_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)

: "${PROJECT_ID:?PROJECT_ID is required}"
: "${PROJECT_NUMBER:?PROJECT_NUMBER is required}"
: "${REGION:?REGION is required}"
: "${TAG:?TAG is required and must be immutable}"
: "${AUTH_HOST:?AUTH_HOST is required, without https://}"
: "${APP_HOST:?APP_HOST is required, without https://}"
: "${API_HOST:?API_HOST is required, without https://}"
: "${SERVICE_NAME:=supay-api}"
: "${MAX_INSTANCES:=3}"
: "${INGRESS:=all}"
: "${PROVISIONING_SERVICE_ACCOUNT:=supay-cloud@$PROJECT_ID.iam.gserviceaccount.com}"
: "${R2_BUCKET:=supay-beta-private}"
: "${ENABLE_EMAIL:=false}"
: "${EMAIL_PROVIDER:=}"
# Preserve deployments that already supplied a custom SMTP endpoint.
if [ -z "$EMAIL_PROVIDER" ]; then
  if [ -n "${SMTP_HOST:-}" ] && [ "$SMTP_HOST" != smtp.azurecomm.net ]; then
    EMAIL_PROVIDER=smtp
  else
    EMAIL_PROVIDER=azure
  fi
fi
: "${SMTP_PORT:=587}"
: "${SMTP_AUTH:=auto}"
: "${OUTPUT_DIR:=$script_dir/rendered}"
: "${IMAGE:=$REGION-docker.pkg.dev/$PROJECT_ID/supay/backend:$TAG}"

case "$TAG" in
  latest|LATEST) printf 'TAG must be immutable; latest is forbidden\n' >&2; exit 1 ;;
esac
case "$ENABLE_EMAIL" in
  true)
    : "${EMAIL_WORKER_URL:?EMAIL_WORKER_URL is required when ENABLE_EMAIL=true}"
    if [ "$EMAIL_PROVIDER" = azure ]; then
      : "${SMTP_HOST:=smtp.azurecomm.net}"
    else
      : "${SMTP_HOST:?SMTP_HOST is required with EMAIL_PROVIDER=smtp}"
    fi
    : "${EMAIL_FROM:?EMAIL_FROM is required when ENABLE_EMAIL=true}"
    ;;
  false) ;;
  *) printf 'ENABLE_EMAIL must be true or false\n' >&2; exit 1 ;;
esac

export PROJECT_ID PROJECT_NUMBER REGION TAG IMAGE AUTH_HOST APP_HOST API_HOST R2_BUCKET SERVICE_NAME MAX_INSTANCES INGRESS PROVISIONING_SERVICE_ACCOUNT
export EMAIL_WORKER_URL="${EMAIL_WORKER_URL-}"
export SMTP_HOST="${SMTP_HOST-}"
export EMAIL_FROM="${EMAIL_FROM-}"
export EMAIL_PROVIDER SMTP_PORT SMTP_AUTH ENABLE_EMAIL

# Validate before substituting into YAML, including quoted values. No cloud
# credentials are needed to render and verify a release locally or in CI.
python3 - <<'PY'
import os
import re

patterns = {
    "PROJECT_ID": r"[a-z][a-z0-9-]{4,61}[a-z0-9]",
    "PROJECT_NUMBER": r"[0-9]+",
    "REGION": r"[a-z]+-[a-z]+[0-9]+",
    "SERVICE_NAME": r"[a-z][a-z0-9-]{0,47}[a-z0-9]",
    "TAG": r"[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}",
    "R2_BUCKET": r"[a-z0-9][a-z0-9.-]{1,61}[a-z0-9]",
    "PROVISIONING_SERVICE_ACCOUNT": r"[a-z][a-z0-9-]*@[a-z][a-z0-9-]*\.iam\.gserviceaccount\.com",
}
hostname = r"[A-Za-z0-9](?:[A-Za-z0-9.-]*[A-Za-z0-9])?"
for name in ("AUTH_HOST", "APP_HOST", "API_HOST"):
    patterns[name] = hostname
for name, pattern in patterns.items():
    if not re.fullmatch(pattern, os.environ[name]):
        raise SystemExit(f"invalid {name}")
if not re.fullmatch(r"[1-9][0-9]*", os.environ["MAX_INSTANCES"]) or int(os.environ["MAX_INSTANCES"]) > 100:
    raise SystemExit("MAX_INSTANCES must be between 1 and 100; budget database connections before increasing it")
if os.environ["INGRESS"] not in ("all", "internal-and-cloud-load-balancing", "internal"):
    raise SystemExit("invalid INGRESS")
image = os.environ["IMAGE"]
if not re.fullmatch(r"[a-z0-9][a-z0-9./_-]+(?::[A-Za-z0-9_.-]+|@sha256:[a-f0-9]{64})", image) or image.lower().endswith(":latest"):
    raise SystemExit("IMAGE must use an explicit non-latest tag or sha256 digest")
for name in ("EMAIL_WORKER_URL", "SMTP_HOST", "EMAIL_FROM"):
    if any(ord(c) < 32 or c in chr(34) + chr(92) for c in os.environ[name]):
        raise SystemExit(f"invalid {name}")
if os.environ["EMAIL_PROVIDER"] not in ("azure", "smtp"):
    raise SystemExit("EMAIL_PROVIDER must be azure or smtp")
if os.environ["SMTP_AUTH"] not in ("auto", "plain", "login"):
    raise SystemExit("SMTP_AUTH must be auto, plain or login")
if not re.fullmatch(r"[0-9]+", os.environ["SMTP_PORT"]) or not 1 <= int(os.environ["SMTP_PORT"]) <= 65535:
    raise SystemExit("invalid SMTP_PORT")
if os.environ["ENABLE_EMAIL"] == "true":
    from email.utils import parseaddr
    from urllib.parse import urlparse
    worker = urlparse(os.environ["EMAIL_WORKER_URL"])
    if worker.scheme != "https" or not worker.hostname or worker.username or worker.query or worker.fragment or worker.path not in ("", "/"):
        raise SystemExit("EMAIL_WORKER_URL must be the HTTPS origin of the worker")
    if not re.fullmatch(hostname, os.environ["SMTP_HOST"]):
        raise SystemExit("invalid SMTP_HOST")
    name, address = parseaddr(os.environ["EMAIL_FROM"])
    if name or address != os.environ["EMAIL_FROM"] or "@" not in address:
        raise SystemExit("EMAIL_FROM must be a verified sender address")
    if os.environ["EMAIL_PROVIDER"] == "azure" and (os.environ["SMTP_HOST"] != "smtp.azurecomm.net" or os.environ["SMTP_PORT"] != "587" or os.environ["SMTP_AUTH"] not in ("auto", "login")):
        raise SystemExit("Azure requires smtp.azurecomm.net:587 with LOGIN and STARTTLS")
PY

mkdir -p "$OUTPUT_DIR"
vars='${PROJECT_ID} ${PROJECT_NUMBER} ${REGION} ${TAG} ${IMAGE} ${AUTH_HOST} ${APP_HOST} ${API_HOST} ${R2_BUCKET} ${SERVICE_NAME} ${MAX_INSTANCES} ${INGRESS} ${PROVISIONING_SERVICE_ACCOUNT} ${EMAIL_WORKER_URL} ${SMTP_HOST} ${EMAIL_FROM} ${EMAIL_PROVIDER} ${SMTP_PORT} ${SMTP_AUTH} ${ENABLE_EMAIL}'

render() {
  input=$1
  output=$2
  envsubst "$vars" <"$script_dir/$input" >"$OUTPUT_DIR/$output"
}

render service.yaml service.yaml
render migrate-job.yaml migrate-job.yaml
if [ "$ENABLE_EMAIL" = true ]; then
  render email-worker.yaml email-worker.yaml
  render email-dispatcher-job.yaml email-dispatcher-job.yaml
else
  rm -f "$OUTPUT_DIR/email-worker.yaml" "$OUTPUT_DIR/email-dispatcher-job.yaml"
fi

python3 - "$OUTPUT_DIR" "$ENABLE_EMAIL" <<'PY'
import pathlib
import sys
import yaml

root = pathlib.Path(sys.argv[1])
email_enabled = sys.argv[2] == "true"
files = sorted(root.glob("*.yaml"))
if not files:
    raise SystemExit("no rendered manifests")

docs = {}
for path in files:
    text = path.read_text(encoding="utf-8")
    if "${" in text:
        raise SystemExit(f"unresolved placeholder in {path}")
    docs[path.name] = yaml.safe_load(text)

service = docs["service.yaml"]
annotations = service["spec"]["template"]["metadata"]["annotations"]
if annotations.get("autoscaling.knative.dev/minScale") != "1":
    raise SystemExit("service minScale must be 1 for background processing")
if annotations.get("run.googleapis.com/cpu-throttling") != "false":
    raise SystemExit("background workers require CPU outside requests")
if service["metadata"]["annotations"].get("run.googleapis.com/ingress") not in ("all", "internal-and-cloud-load-balancing", "internal"):
    raise SystemExit("invalid ingress")

container = service["spec"]["template"]["spec"]["containers"][0]
env = {item["name"]: item.get("value") for item in container["env"]}
required = {
    "DEPLOYMENT_MODE": "cloud",
    "AUTO_MIGRATE": "false",
    "STORAGE_DRIVER": "r2",
    "INVOICE_EMAIL_ENABLED": "true" if email_enabled else "false",
    "RUN_MODE": "both",
    "CLOUD_METRICS_ENABLED": "false",
}
for name, expected in required.items():
    if env.get(name) != expected:
        raise SystemExit(f"{name} must be {expected!r}")
if "R2_PUBLIC_URL" in env:
    raise SystemExit("R2_PUBLIC_URL must not be configured")
if not container["image"] or container["image"].endswith(":latest"):
    raise SystemExit("service image must use an immutable non-latest tag")
if not env.get("BETTER_AUTH_URL", "").startswith("https://"):
    raise SystemExit("BETTER_AUTH_URL must be HTTPS")
if not env.get("CORS_ALLOWED_ORIGINS", "").startswith("https://"):
    raise SystemExit("CORS_ALLOWED_ORIGINS must be HTTPS")
if not env.get("CLOUD_PROVISIONING_AUDIENCE", "").startswith("https://") or not env.get("CLOUD_PROVISIONING_SERVICE_ACCOUNT", "").endswith(".iam.gserviceaccount.com"):
    raise SystemExit("cloud provisioning service identity is required")
if container["startupProbe"]["httpGet"]["path"] != "/ready":
    raise SystemExit("startup must verify database connectivity")

migrate = docs["migrate-job.yaml"]
command = migrate["spec"]["template"]["spec"]["template"]["spec"]["containers"][0]["command"]
if command != ["/app/supay-migrate"]:
    raise SystemExit("migration Job must run /app/supay-migrate")

if email_enabled and not {"email-worker.yaml", "email-dispatcher-job.yaml"}.issubset(docs):
    raise SystemExit("email manifests missing")
if email_enabled:
    worker = docs["email-worker.yaml"]
    worker_container = worker["spec"]["template"]["spec"]["containers"][0]
    worker_env = {item["name"]: item.get("value") for item in worker_container["env"]}
    if worker["metadata"]["annotations"]["run.googleapis.com/ingress"] != "internal":
        raise SystemExit("email worker must remain private")
    if worker_container["image"] != container["image"]:
        raise SystemExit("email worker must use the release image")
    if worker_env["EMAIL_WORKER_URL"] != env["EMAIL_WORKER_URL"]:
        raise SystemExit("worker audience and publisher URL must agree")
if not email_enabled and ({"email-worker.yaml", "email-dispatcher-job.yaml"} & set(docs)):
    raise SystemExit("email manifests rendered while email is disabled")

print(f"validated {len(files)} Cloud Run manifest(s) in {root}")
PY

printf 'Rendered image: %s\n' "$IMAGE"
