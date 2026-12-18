#!/bin/bash
# test-terminal-api.sh
# Script to test the Terminal API.

set -euo pipefail

API_URL="${API_URL:-http://localhost:8080}"
ADMIN_USER="${ADMIN_USER:-admin@local.dev}"
ADMIN_PASSWORD="${ADMIN_PASSWORD:-Admin1234!}"
CLUSTER_ID="${CLUSTER_ID:-local-cluster}"
KRKN_NAMESPACE="${KRKN_NAMESPACE:-krkn-operator-system}"
COMMAND="kubectl get pods -n default"

# Timeout configuration
CURL_CONNECT_TIMEOUT=5
CURL_MAX_TIME=15
DISCOVERY_TIMEOUT=60

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m'

# Logging functions
print_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Check required dependencies
for cmd in curl jq kubectl base64; do
    if ! command -v "$cmd" &> /dev/null; then
        print_error "$cmd is not installed."
        exit 1
    fi
done

# Create temporary files for API requests and responses
TARGET_REQUEST=$(mktemp)
TARGET_RESPONSE=$(mktemp)
RESPONSE_FILE=$(mktemp)
TERMINAL_REQUEST=$(mktemp)

chmod 600 "$TARGET_REQUEST" "$TARGET_RESPONSE" \
    "$RESPONSE_FILE" "$TERMINAL_REQUEST"

cleanup() {
    rm -f "$TARGET_REQUEST" "$TARGET_RESPONSE" \
        "$RESPONSE_FILE" "$TERMINAL_REQUEST"
}
trap cleanup EXIT

# Login and obtain JWT token
print_info "Logging in..."

LOGIN_REQUEST=$(jq -n \
    --arg userId "$ADMIN_USER" \
    --arg password "$ADMIN_PASSWORD" \
    '{userId:$userId,password:$password}')

LOGIN_RESPONSE=$(curl -fsS \
    --connect-timeout "$CURL_CONNECT_TIMEOUT" \
    --max-time "$CURL_MAX_TIME" \
    -X POST "$API_URL/api/v1/auth/login" \
    -H "Content-Type: application/json" \
    --data "$LOGIN_REQUEST")

TOKEN=$(echo "$LOGIN_RESPONSE" | jq -r '.token // empty')

if [ -z "$TOKEN" ]; then
    print_error "Login failed or JWT token was not found in the response."
    echo "$LOGIN_RESPONSE" | jq .
    exit 1
fi

print_info "Login successful. JWT token obtained."

# Get the current cluster API URL from kubeconfig
print_info "Reading current cluster configuration..."

CLUSTER_API_URL=$(kubectl config view --raw --minify \
    -o jsonpath='{.clusters[0].cluster.server}')

if [ -z "$CLUSTER_API_URL" ]; then
    print_error "Could not determine the cluster API URL from kubeconfig."
    exit 1
fi

KUBECONFIG_B64="$(kubectl config view --raw --minify --flatten | base64 | tr -d '\n')"

# Prepare registration/update request using the current kubeconfig
jq -n \
    --arg kubeconfig "$KUBECONFIG_B64" \
    --arg clusterName "$CLUSTER_ID" \
    '{clusterName:$clusterName,secretType:"kubeconfig",kubeconfig:$kubeconfig}' \
    > "$TARGET_REQUEST"

# Register the cluster using the current kubeconfig
print_info "Registering cluster: $CLUSTER_ID..."

TARGET_STATUS=$(curl -sS \
    --connect-timeout "$CURL_CONNECT_TIMEOUT" \
    --max-time "$CURL_MAX_TIME" \
    -o "$TARGET_RESPONSE" -w "%{http_code}" \
    -X POST "$API_URL/api/v1/operator/targets" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    --data-binary "@$TARGET_REQUEST")

if [[ "$TARGET_STATUS" =~ ^2 ]]; then
    print_info "Cluster registered successfully."

elif [ "$TARGET_STATUS" = "409" ]; then
    print_warning "Cluster is already registered. Checking existing registrations..."

    EXISTING_TARGETS=$(curl -fsS \
        --connect-timeout "$CURL_CONNECT_TIMEOUT" \
        --max-time "$CURL_MAX_TIME" \
        "$API_URL/api/v1/operator/targets" \
        -H "Authorization: Bearer $TOKEN")

    EXISTING_UUID=$(echo "$EXISTING_TARGETS" | jq -r \
        --arg cluster "$CLUSTER_ID" \
        --arg apiURL "$CLUSTER_API_URL" \
        '.targets[]?
         | select(.clusterName == $cluster and .clusterAPIURL == $apiURL)
         | .uuid' | head -n 1)

    if [ -z "$EXISTING_UUID" ]; then
        print_error "Registration conflict: no existing target matches both the cluster name and API URL."
        cat "$TARGET_RESPONSE"
        print_info "Existing registered targets:"
        echo "$EXISTING_TARGETS" | jq '.targets'
        exit 1
    fi

    # Update the existing target with the current kubeconfig
    print_info "Updating existing registration with the current kubeconfig..."

    UPDATE_STATUS=$(curl -sS \
        --connect-timeout "$CURL_CONNECT_TIMEOUT" \
        --max-time "$CURL_MAX_TIME" \
        -o "$TARGET_RESPONSE" -w "%{http_code}" \
        -X PUT "$API_URL/api/v1/operator/targets/$EXISTING_UUID" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $TOKEN" \
        --data-binary "@$TARGET_REQUEST")

    if [ "$UPDATE_STATUS" = "200" ]; then
        print_info "Existing registration updated successfully."
    else
        print_error "Failed to update existing registration (HTTP $UPDATE_STATUS)."
        cat "$TARGET_RESPONSE"
        exit 1
    fi

else
    print_error "Cluster registration failed (HTTP $TARGET_STATUS)."
    cat "$TARGET_RESPONSE"
    exit 1
fi

# Create a discovery request
print_info "Creating KrknTargetRequest..."

DISCOVERY_RESPONSE=$(curl -fsS \
    --connect-timeout "$CURL_CONNECT_TIMEOUT" \
    --max-time "$CURL_MAX_TIME" \
    -X POST "$API_URL/api/v1/targets" \
    -H "Authorization: Bearer $TOKEN")

UUID=$(echo "$DISCOVERY_RESPONSE" | jq -r '.uuid // empty')

if [ -z "$UUID" ]; then
    print_error "Failed to obtain KrknTargetRequest UUID."
    echo "$DISCOVERY_RESPONSE" | jq .
    exit 1
fi

print_info "Discovery request created. UUID: $UUID"

# Wait for the expected cluster to appear in targetData
print_info "Waiting for cluster discovery: $CLUSTER_ID..."

DISCOVERED=false
DISCOVERY_DEADLINE=$((SECONDS + DISCOVERY_TIMEOUT))

while (( SECONDS < DISCOVERY_DEADLINE )); do
    REMAINING=$((DISCOVERY_DEADLINE - SECONDS))

    if kubectl get krkntargetrequest "$UUID" \
        -n "$KRKN_NAMESPACE" \
        --request-timeout="${REMAINING}s" \
        -o json 2>/dev/null |
        jq -e --arg cluster "$CLUSTER_ID" \
        'any(.status.targetData["krkn-operator"][]?;
            .["cluster-name"] == $cluster
        )' > /dev/null 2>&1; then

        DISCOVERED=true
        break
    fi

    REMAINING=$((DISCOVERY_DEADLINE - SECONDS))

    if (( REMAINING <= 0 )); then
        break
    fi

    if (( REMAINING >= 2 )); then
        sleep 2
    else
        sleep "$REMAINING"
    fi
done

if [ "$DISCOVERED" != "true" ]; then
    print_error "Cluster '$CLUSTER_ID' was not discovered within ${DISCOVERY_TIMEOUT} seconds."
    print_info "Check the KrknTargetRequest:"
    kubectl get krkntargetrequest "$UUID" \
        -n "$KRKN_NAMESPACE" \
        --request-timeout=5s \
        -o yaml || true
    exit 1
fi

print_info "Cluster '$CLUSTER_ID' discovered successfully."

# Prepare Terminal API request
jq -n \
    --arg cluster_id "$CLUSTER_ID" \
    --arg uuid "$UUID" \
    --arg command "$COMMAND" \
    '{cluster_id:$cluster_id,uuid:$uuid,command:$command}' \
    > "$TERMINAL_REQUEST"

# Execute terminal command
print_info "Executing Terminal API command: $COMMAND"

HTTP_STATUS=$(curl -sS \
    --connect-timeout "$CURL_CONNECT_TIMEOUT" \
    --max-time "$CURL_MAX_TIME" \
    -o "$RESPONSE_FILE" -w "%{http_code}" \
    -X POST "$API_URL/api/v1/terminal" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    --data-binary "@$TERMINAL_REQUEST")

if [ "$HTTP_STATUS" != "200" ]; then
    print_error "Terminal API returned HTTP $HTTP_STATUS."
    cat "$RESPONSE_FILE"
    exit 1
fi

# Validate and display response
if ! jq -e . "$RESPONSE_FILE" > /dev/null; then
    print_error "Invalid JSON response."
    cat "$RESPONSE_FILE"
    exit 1
fi

EXIT_CODE=$(jq -r '.exit_code // 1' "$RESPONSE_FILE")
STDOUT_B64=$(jq -r '.stdout_base64 // ""' "$RESPONSE_FILE")
STDERR_B64=$(jq -r '.stderr_base64 // ""' "$RESPONSE_FILE")
ERROR=$(jq -r '.error // ""' "$RESPONSE_FILE")

echo ""
echo "========== Terminal API Response =========="

if [ -n "$STDOUT_B64" ]; then
    echo ""
    echo "----- stdout -----"
    if [ "$(uname)" = "Darwin" ]; then
        printf '%s' "$STDOUT_B64" | base64 -D
    else
        printf '%s' "$STDOUT_B64" | base64 -d
    fi
fi

if [ -n "$STDERR_B64" ]; then
    echo ""
    echo "----- stderr -----"
    if [ "$(uname)" = "Darwin" ]; then
        printf '%s' "$STDERR_B64" | base64 -D
    else
        printf '%s' "$STDERR_B64" | base64 -d
    fi
fi

echo ""
echo "Exit code: $EXIT_CODE"

if [ -n "$ERROR" ]; then
    print_error "Error: $ERROR"
fi

if [ "$EXIT_CODE" -eq 0 ]; then
    echo ""
    print_info "Terminal API end-to-end test completed successfully."
else
    echo ""
    print_error "Terminal command execution failed."
    exit 1
fi
