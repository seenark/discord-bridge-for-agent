#!/usr/bin/env bash
# Deploy a CI-built Relay image to the homelab.
#
#   scripts/deploy.sh          deploy the newest main commit that has a green image build
#   scripts/deploy.sh <sha>    deploy (or roll back to) that commit's image
#
# Host settings come from the git-ignored .env.deploy.local:
#   DEPLOY_HOST   ssh host alias
#   DEPLOY_DIR    directory on the host holding compose.yaml and .env
#   DEPLOY_URL    public origin, checked after the deploy
set -euo pipefail
cd "$(dirname "$0")/.."

[[ -f .env.deploy.local ]] || { echo "missing .env.deploy.local (see docs/homelab.local.md)" >&2; exit 1; }
# shellcheck disable=SC1091
source .env.deploy.local
: "${DEPLOY_HOST:?}" "${DEPLOY_DIR:?}" "${DEPLOY_URL:?}"

workflow=docker.yml
sha=${1:-}

if [[ -z $sha ]]; then
  git fetch -q origin main
  head=$(git rev-parse origin/main)
  # A push registers its build a few seconds late; give it ~30s to show up.
  # Docs-only pushes never get a build (paths-ignore), so none appears for them.
  run=
  for _ in $(seq 10); do
    run=$(gh run list --workflow "$workflow" --commit "$head" --limit 1 --json databaseId,status -q '.[] | "\(.databaseId) \(.status)"')
    [[ -n $run ]] && break
    sleep 3
  done
  if [[ -n $run ]]; then
    # Exits non-zero (and stops the deploy) if HEAD's build failed.
    [[ ${run#* } == completed ]] || echo "waiting for the image build of ${head:0:7} (run ${run% *})"
    gh run watch "${run% *}" --exit-status --interval 10 >/dev/null
    sha=$head
  else
    sha=$(gh run list --workflow "$workflow" --branch main --status success --limit 1 --json headSha -q '.[0].headSha')
    [[ -n $sha ]] || { echo "no successful image build on main" >&2; exit 1; }
    echo "origin/main ${head:0:7} has no image of its own (docs-only?); deploying ${sha:0:7}"
  fi
fi
# CI tags images with the full sha; accept a short one.
sha=$(git rev-parse --verify --quiet "$sha^{commit}") || { echo "unknown commit; try git fetch" >&2; exit 1; }

echo "deploying ${sha:0:7} to $DEPLOY_HOST:$DEPLOY_DIR"
ssh "$DEPLOY_HOST" bash -s -- "$DEPLOY_DIR" "$sha" <<'REMOTE'
set -euo pipefail
dir=$1 sha=$2
cd ~/"$dir"
project=$(basename "$PWD")

# Pull before touching anything, so a missing image leaves the running version alone.
RELAY_TAG=$sha docker compose pull -q relay

# Back up the data volume; keep the five newest backups.
mkdir -p ~/backups
docker run --rm -v "${project}_relay-data:/data:ro" -v ~/backups:/b alpine \
  tar czf "/b/${project}-$(date +%Y%m%d-%H%M%S).tgz" -C /data .
ls -1t ~/backups/"${project}"-*.tgz | tail -n +6 | xargs -r rm --

if grep -q '^RELAY_TAG=' .env; then
  sed -i "s/^RELAY_TAG=.*/RELAY_TAG=$sha/" .env
else
  echo "RELAY_TAG=$sha" >> .env
fi
docker compose up -d relay

port=$(sed -n 's/^RELAY_PORT=//p' .env); port=${port:-8080}
for _ in $(seq 30); do
  curl -fsS "localhost:$port/healthz" >/dev/null 2>&1 && break
  sleep 1
done
curl -fsS "localhost:$port/healthz" >/dev/null || { docker compose logs --tail 30 relay; exit 1; }
docker compose logs --tail 5 relay | grep -v GIN-debug || true
REMOTE

if curl -fsS -m 10 "$DEPLOY_URL/healthz" >/dev/null; then
  echo "ok: $DEPLOY_URL is serving ${sha:0:7}"
else
  echo "warning: deployed, but $DEPLOY_URL/healthz is not reachable (check the Cloudflare Tunnel)" >&2
fi
