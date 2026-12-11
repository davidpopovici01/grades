#!/bin/bash
set -e

# Deploys the portal to the production VPS.
#
# Runs over SSH as the unprivileged "portal" user, not root: it can only
# write under /opt/portal and use the specific service-management commands
# allowed by the narrow sudoers rule installed by scripts/server-setup.sh.
#
# The binary and the frontend assets switch as one release: both upload next
# to the live versions and swap in a single step, keeping .prev copies. If the
# restart fails or the post-deploy health check does not pass, both are
# rolled back automatically.
#
# portal.service changes are installed through a narrow sudoers rule. The
# previous installed unit is retained for rollback, and systemd reloads before
# restart when the unit changes.
#
# Env overrides: SERVER, REMOTE_DIR, HEALTH_URL.

SERVER="${SERVER:-portal@185.223.207.226}"
REMOTE_DIR="/opt/portal"
HEALTH_URL="${HEALTH_URL:-https://grades.mrpopovici.com/api/health}"

cd "$(dirname "$0")/.."

# rollback restores the previous binary and frontend assets, if any exist.
# rollback restores the previous release. The .new staging artifacts double as
# markers of how far activation got: if portal.new is still there, the swap
# never happened and the live binary must not be touched; if it is gone and
# no portal.prev exists, this was a first deploy and the partially activated
# binary is removed instead.
rollback() {
    echo "Rolling back to the previous release..."
    ssh "${SERVER}" "cd ${REMOTE_DIR} && \
        if [ -f portal.prev ]; then mv portal.prev portal; elif [ ! -f portal.new ]; then rm -f portal; fi && \
        if [ -d static.prev ]; then rm -rf static && mv static.prev static; elif [ ! -d static.new ]; then rm -rf static; fi && \
        if [ -f portal.service.prev ]; then sudo cp portal.service.prev /etc/systemd/system/portal.service && sudo systemctl daemon-reload; fi && \
        sudo systemctl restart portal" || true
}

echo "Building..."
./scripts/build-portal.sh

echo "Uploading to ${SERVER}..."
rsync -avz dist/portal "${SERVER}:${REMOTE_DIR}/portal.new"
rsync -avz --delete --delay-updates portal-web/dist/ "${SERVER}:${REMOTE_DIR}/static.new/"
rsync -avz scripts/portal.service "${SERVER}:${REMOTE_DIR}/portal.service"

echo "Activating new release..."
if ssh "${SERVER}" "set -e; cd ${REMOTE_DIR}; \
    if [ -f portal ]; then cp -f portal portal.prev; fi; \
    if [ -d static ]; then rm -rf static.prev && mv static static.prev; fi; \
    mv portal.new portal; \
    mv static.new static"; then
    :
else
    status=$?
    echo "Activation failed."
    rollback
    exit "${status}"
fi

echo "Updating service unit if needed..."
if ssh "${SERVER}" "set -e; cd ${REMOTE_DIR}; \
    if ! cmp -s portal.service /etc/systemd/system/portal.service; then \
        cp /etc/systemd/system/portal.service portal.service.prev; \
        sudo cp /opt/portal/portal.service /etc/systemd/system/portal.service; \
        sudo systemctl daemon-reload; \
    fi"; then
    :
else
    status=$?
    echo "Service unit update failed."
    rollback
    exit "${status}"
fi

echo "Restarting portal service..."
if ssh "${SERVER}" "sudo systemctl restart portal"; then
    :
else
    status=$?
    echo "Service restart failed."
    rollback
    exit "${status}"
fi

echo "Waiting for health check at ${HEALTH_URL}..."
healthy=0
for _ in $(seq 1 15); do
    if curl -fsS --max-time 5 "${HEALTH_URL}" > /dev/null 2>&1; then
        healthy=1
        break
    fi
    sleep 2
done

if [ "${healthy}" != "1" ]; then
    echo "Health check failed."
    rollback
    exit 1
fi

echo "Deployed successfully: $(curl -fsS "${HEALTH_URL}")"
