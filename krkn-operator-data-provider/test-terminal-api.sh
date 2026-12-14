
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

# Login and obtain JWT token
print_info "Logging in..."

LOGIN_RESPONSE=$(curl -fsS -X POST "$API_URL/api/v1/auth/login" \
    -H "Content-Type: application/json" \
    -d "$(jq -n \
        --arg userId "$ADMIN_USER" \
        --arg password "$ADMIN_PASSWORD" \
        '{userId:$userId,password:$password}')")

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

KUBECONFIG_B64="$(kubectl config view --raw --minify | base64 | tr -d '\n')"

# Register the cluster using the current kubeconfig
print_info "Registering cluster: $CLUSTER_ID..."

TARGET_RESPONSE=$(mktemp)
trap 'rm -f "$TARGET_RESPONSE"' EXIT

TARGET_STATUS=$(jq -n \
    --arg kubeconfig "$KUBECONFIG_B64" \
    --arg clusterName "$CLUSTER_ID" \
    '{clusterName:$clusterName,secretType:"kubeconfig",kubeconfig:$kubeconfig}' |
    curl -sS -o "$TARGET_RESPONSE" -w "%{http_code}" \
        -X POST "$API_URL/api/v1/operator/targets" \
        -H "Content-Type: application/json" \
        -H "Authorization: Bearer $TOKEN" \
        --data-binary @-)

if [[ "$TARGET_STATUS" =~ ^2 ]]; then
    print_info "Cluster registered successfully."

elif [ "$TARGET_STATUS" = "409" ]; then
    print_warning "Cluster registration returned a conflict. Checking existing registrations..."

    EXISTING_TARGETS=$(curl -fsS \
        "$API_URL/api/v1/operator/targets" \
        -H "Authorization: Bearer $TOKEN")

    if echo "$EXISTING_TARGETS" | jq -e \
        --arg cluster "$CLUSTER_ID" \
        --arg apiURL "$CLUSTER_API_URL" \
        'any(.targets[]?;
            .clusterName == $cluster and .clusterAPIURL == $apiURL
        )' > /dev/null; then

        print_warning "The same cluster name and API URL are already registered. Continuing."

    else
        print_error "Registration conflict: the existing registration does not match the requested cluster."
        echo "$TARGET_RESPONSE"
        print_info "Existing registered targets:"
        echo "$EXISTING_TARGETS" | jq '.targets'
        exit 1
    fi

else
    print_error "Cluster registration failed (HTTP $TARGET_STATUS)."
    cat "$TARGET_RESPONSE"
    exit 1
fi

# Create a discovery request
print_info "Creating KrknTargetRequest..."

DISCOVERY_RESPONSE=$(curl -fsS -X POST "$API_URL/api/v1/targets" \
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

for attempt in {1..30}; do
    if kubectl get krkntargetrequest "$UUID" \
        -n "$KRKN_NAMESPACE" -o json 2>/dev/null |
        jq -e --arg cluster "$CLUSTER_ID" \
        'any(.status.targetData["krkn-operator"][]?;
            .["cluster-name"] == $cluster
        )' > /dev/null 2>&1; then

        DISCOVERED=true
        break
    fi

    sleep 2
done

if [ "$DISCOVERED" != "true" ]; then
    print_error "Cluster '$CLUSTER_ID' was not discovered within 60 seconds."
    print_info "Check the KrknTargetRequest:"
    kubectl get krkntargetrequest "$UUID" -n "$KRKN_NAMESPACE" -o yaml
    exit 1
fi

print_info "Cluster '$CLUSTER_ID' discovered successfully."

# Execute terminal command
print_info "Executing Terminal API command: $COMMAND"

RESPONSE_FILE=$(mktemp)
trap 'rm -f "$TARGET_RESPONSE" "$RESPONSE_FILE"' EXIT

HTTP_STATUS=$(curl -sS -o "$RESPONSE_FILE" -w "%{http_code}" \
    -X POST "$API_URL/api/v1/terminal" \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    -d "$(jq -n \
        --arg cluster_id "$CLUSTER_ID" \
        --arg uuid "$UUID" \
        --arg command "$COMMAND" \
        '{cluster_id:$cluster_id,uuid:$uuid,command:$command}')")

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
