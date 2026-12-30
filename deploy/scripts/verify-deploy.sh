#!/usr/bin/env bash
# Checks that what is live answers properly, and rolls a service back to its
# previous deploy when it does not.
#
#   verify-deploy.sh smoke             check every URL in SMOKE_URLS
#   verify-deploy.sh wait-render ID    wait for commit $COMMIT to go live on a Render service
#   verify-deploy.sh rollback-render ID    put a Render service back on its previous deploy
#   verify-deploy.sh rollback-netlify ID   publish a Netlify site's previous production deploy
#
# Settings come from the environment, never from arguments, so tokens do not
# show in process lists or logs:
#   SMOKE_URLS         lines of "URL" or "URL|text the answer must contain"
#   COMMIT             the commit that was just deployed
#   RENDER_API_KEY     for the Render commands
#   NETLIFY_AUTH_TOKEN for the Netlify command
set -euo pipefail

RENDER_API="https://api.render.com/v1"
NETLIFY_API="https://api.netlify.com/api/v1"

log() { printf '%s\n' "$*" >&2; }
die() { log "error: $*"; exit 1; }
need() { [ -n "${!1:-}" ] || die "$1 is not set"; }

# One URL: up to 8 tries, 15 seconds apart. Free hosting sleeps when idle and
# can take a minute to wake, so the first tries are allowed to fail.
check_url() {
  local url="$1" expect="${2:-}" try body status
  for try in 1 2 3 4 5 6 7 8; do
    body="$(mktemp)"
    status="$(curl --silent --show-error --location --max-time 60 --output "$body" --write-out '%{http_code}' "$url" 2>/dev/null || echo 000)"
    if [ "$status" = "200" ] && { [ -z "$expect" ] || grep -qF -- "$expect" "$body"; }; then
      rm -f "$body"
      log "ok    $url"
      return 0
    fi
    rm -f "$body"
    log "wait  $url answered $status (try $try of 8)"
    sleep 15
  done
  log "FAIL  $url"
  return 1
}

smoke() {
  need SMOKE_URLS
  local failed=0 line url expect
  while IFS= read -r line; do
    line="${line#"${line%%[![:space:]]*}"}"
    [ -z "$line" ] && continue
    url="${line%%|*}"
    expect=""
    [ "$url" != "$line" ] && expect="${line#*|}"
    check_url "$url" "$expect" || failed=1
  done <<< "$SMOKE_URLS"
  return "$failed"
}

render() { # METHOD PATH [JSON]
  local method="$1" path="$2" data="${3:-}"
  local args=(--silent --show-error --fail-with-body --max-time 30 -X "$method"
    -H "Authorization: Bearer ${RENDER_API_KEY}" -H "Accept: application/json")
  [ -n "$data" ] && args+=(-H "Content-Type: application/json" --data "$data")
  curl "${args[@]}" "${RENDER_API}${path}"
}

# Waits up to 20 minutes for this commit's deploy to finish. Exit 0: it is
# live. Exit 3: Render refused it (a failed build or health check), so the
# previous deploy is still serving and there is nothing to roll back.
wait_render() {
  need RENDER_API_KEY; need COMMIT
  local service="$1" status try
  for try in $(seq 1 80); do
    status="$(render GET "/services/${service}/deploys?limit=10" \
      | jq -r --arg c "$COMMIT" '[.[].deploy | select(.commit.id == $c)][0].status // "none"')"
    case "$status" in
      live) log "render: $service is live on ${COMMIT:0:7}"; return 0 ;;
      build_failed|update_failed|pre_deploy_failed|canceled)
        log "render: the deploy of ${COMMIT:0:7} to $service ended as $status; the previous deploy is still live"
        return 3 ;;
      deactivated) log "render: a newer deploy has already replaced ${COMMIT:0:7} on $service"; return 0 ;;
    esac
    sleep 15
  done
  die "render: $service did not finish deploying ${COMMIT:0:7} within 20 minutes"
}

rollback_render() {
  need RENDER_API_KEY
  local service="$1" target
  # The newest deploy that was live before the current one.
  target="$(render GET "/services/${service}/deploys?limit=20" \
    | jq -r '[.[].deploy | select(.status == "deactivated")][0].id // empty')"
  [ -n "$target" ] || die "render: $service has no earlier deploy to go back to"
  log "render: rolling $service back to deploy $target"
  render POST "/services/${service}/rollback" "$(jq -nc --arg id "$target" '{deployId: $id}')" >/dev/null
  log "render: rollback of $service started. Render may have turned automatic deploys off for it: turn them back on in the dashboard once the fix is merged."
}

rollback_netlify() {
  need NETLIFY_AUTH_TOKEN
  local site="$1" target
  local auth=(-H "Authorization: Bearer ${NETLIFY_AUTH_TOKEN}" -H "Accept: application/json")
  # Production deploys, newest first: the first is the bad one, the next
  # finished one is what was live before it.
  target="$(curl --silent --show-error --fail-with-body --max-time 30 "${auth[@]}" \
      "${NETLIFY_API}/sites/${site}/deploys?per_page=20" \
    | jq -r '[.[] | select(.context == "production" and .state == "ready")][1].id // empty')"
  [ -n "$target" ] || die "netlify: $site has no earlier production deploy to go back to"
  log "netlify: publishing earlier deploy $target on $site"
  curl --silent --show-error --fail-with-body --max-time 30 -X POST "${auth[@]}" \
    "${NETLIFY_API}/sites/${site}/deploys/${target}/restore" >/dev/null
  log "netlify: $site is back on deploy $target. The next push to main publishes over it."
}

case "${1:-}" in
  smoke) smoke ;;
  wait-render) [ -n "${2:-}" ] || die "give the Render service id"; wait_render "$2" ;;
  rollback-render) [ -n "${2:-}" ] || die "give the Render service id"; rollback_render "$2" ;;
  rollback-netlify) [ -n "${2:-}" ] || die "give the Netlify site id"; rollback_netlify "$2" ;;
  *) die "usage: verify-deploy.sh smoke | wait-render ID | rollback-render ID | rollback-netlify ID" ;;
esac
