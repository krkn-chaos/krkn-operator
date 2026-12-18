#!/bin/bash
# start_operator.sh
# Script to build and run the krkn-operator locally

set -eo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# Default values
API_PORT=${API_PORT:-8080}
METRICS_ADDR=${METRICS_ADDR:-":8443"}
HEALTH_PROBE_ADDR=${HEALTH_PROBE_ADDR:-":8083"}
GRPC_SERVER_ADDR="localhost:50051"
KRKN_NAMESPACE=${KRKN_NAMESPACE:-"krkn-operator-system"}
INSTALL_CRDS=${INSTALL_CRDS:-true}
BUILD=${BUILD:-true}

# Function to print colored messages
print_info() {
    echo -e "${GREEN}[INFO]${NC} $1"
}

print_warning() {
    echo -e "${YELLOW}[WARN]${NC} $1"
}

print_error() {
    echo -e "${RED}[ERROR]${NC} $1"
}

# Function to check prerequisites
check_prerequisites() {
    print_info "Checking prerequisites..."

    # Check if kubectl is installed
    if ! command -v kubectl &> /dev/null; then
        print_error "kubectl not found. Please install kubectl first."
        exit 1
    fi

    # Check if helm is installed (needed for RBAC resource rendering)
    if ! command -v helm &> /dev/null; then
        print_error "helm not found. Please install helm first."
        exit 1
    fi

    # Check if kubectl can connect to a cluster
    if ! kubectl cluster-info &> /dev/null; then
        print_error "Cannot connect to Kubernetes cluster. Please check your kubeconfig."
        exit 1
    fi

    print_info "Cluster connection: OK"
    kubectl cluster-info | head -n 1
}

# Function to install CRDs
install_crds() {
    if [ "$INSTALL_CRDS" = "true" ]; then
        print_info "Installing CRDs..."
        make install
        print_info "CRDs installed successfully"
    else
        print_warning "Skipping CRD installation (INSTALL_CRDS=false)"
        print_warning "If API fields are missing on CRs (e.g. cloudCredentialRef), run: make install"
    fi
}

# Function to create service account and RBAC
create_service_account() {
    print_info "Creating service account and RBAC..."

    SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
    CHART_DIR="${SCRIPT_DIR}/charts/krkn-operator"

    # Ensure namespace exists
    if ! kubectl get namespace "${KRKN_NAMESPACE}" &> /dev/null; then
        print_info "Creating namespace ${KRKN_NAMESPACE}..."
        kubectl create namespace "${KRKN_NAMESPACE}" || {
            print_error "Failed to create namespace ${KRKN_NAMESPACE}"
            return 1
        }
    fi

    # Render and apply ServiceAccount + ClusterRole + ClusterRoleBinding
    # from the existing Helm chart (single source of truth).
    helm template krkn-operator "${CHART_DIR}" \
        --namespace "${KRKN_NAMESPACE}" \
        --show-only templates/operator/scenario-runner-sa.yaml \
        --show-only templates/operator/scenario-runner-rbac.yaml \
        | kubectl apply -f - || {
        print_error "Failed to create service account and RBAC"
        return 1
    }

    # Handle OpenShift: grant anyuid SCC if available.
    # Check explicitly so transient API errors don't silently skip SCC setup.
    # Use --api-group filter instead of listing all resources (much faster on large clusters).
    if ! api_output=$(kubectl api-resources --api-group=security.openshift.io 2>&1); then
        print_warning "Could not query security.openshift.io API group, skipping OpenShift SCC check"
        print_warning "If running on OpenShift, manually grant anyuid SCC to the scenario-runner service account"
    elif echo "${api_output}" | grep -q "securitycontextconstraints"; then
        print_info "OpenShift detected, granting anyuid SCC..."
        helm template krkn-operator "${CHART_DIR}" \
            --namespace "${KRKN_NAMESPACE}" \
            --api-versions "security.openshift.io/v1/SecurityContextConstraints" \
            --show-only templates/openshift/scc-anyuid-binding.yaml \
            | kubectl apply -f - || {
            print_error "Failed to apply anyuid SCC binding"
            return 1
        }
    fi

    print_info "Service account and RBAC created successfully"
}

# Function to build the operator
build_operator() {
    if [ "$BUILD" = "true" ]; then
        print_info "Building operator..."
        make build
        print_info "Build completed successfully"
    else
        print_warning "Skipping build (BUILD=false)"
    fi
}

# Function to run the operator
run_operator() {
    print_info "Starting krkn-operator..."
    print_info "Configuration:"
    print_info "  API Port: $API_PORT"
    print_info "  Metrics Address: $METRICS_ADDR"
    print_info "  Health Probe Address: $HEALTH_PROBE_ADDR"
    print_info "  gRPC Server Address: $GRPC_SERVER_ADDR"
    print_info "  KrknTargetRequest Namespace: $KRKN_NAMESPACE"
    echo ""
    print_info "Press Ctrl+C to stop the operator"
    echo ""

    # Bootstrap scenario-runner SA/RBAC in KRKN_NAMESPACE (separate init pass; flag exits after bootstrap).
    print_info "Bootstrapping scenario-runner resources in namespace: $KRKN_NAMESPACE"
    POD_NAMESPACE="${KRKN_NAMESPACE}" ./bin/manager \
        --bootstrap-resources \
        --metrics-bind-address=0 \
        --leader-elect=false

    # Run the operator with custom flags and export namespaces.
    # POD_NAMESPACE must match KRKN_NAMESPACE so the cache and all components
    # watch the same namespace. Without this the operator falls back to the
    # hardcoded "krkn-operator-system" while KRKN_NAMESPACE may differ.
    export KRKN_NAMESPACE
    export POD_NAMESPACE="${KRKN_NAMESPACE}"
    ./bin/manager \
        --api-port="$API_PORT" \
        --metrics-bind-address="$METRICS_ADDR" \
        --health-probe-bind-address="$HEALTH_PROBE_ADDR" \
        --grpc-server-address="$GRPC_SERVER_ADDR" \
        --metrics-secure=false \
        --leader-elect=false
}

# Function to cleanup on exit
cleanup() {
    print_info "Shutting down operator..."
    exit 0
}

# Trap SIGINT and SIGTERM for cleanup
trap cleanup SIGINT SIGTERM

# Main execution
main() {
    echo ""
    print_info "=== krkn-operator Launcher ==="
    echo ""

    check_prerequisites
    install_crds
    create_service_account
    build_operator
    run_operator
}

# Show usage
usage() {
    cat << EOF
Usage: $0 [options]

Options:
    -h, --help              Show this help message
    -p, --api-port PORT     Set REST API port (default: 8080)
    -m, --metrics ADDR      Set metrics address (default: :8443)
    -H, --health ADDR       Set health probe address (default: :8083)
    --skip-crds             Skip CRD installation
    --skip-build            Skip operator build
    --grpc-server-address ADDR    Set gRPC data provider address (default: localhost:50051)

Environment variables:
    API_PORT                REST API port (default: 8080)
    METRICS_ADDR            Metrics endpoint address (default: :8443)
    HEALTH_PROBE_ADDR       Health probe address (default: :8083)
    KRKN_NAMESPACE          Namespace for KrknTargetRequest CRs (default: krkn-operator-system)
    INSTALL_CRDS            Install CRDs (default: true)
    BUILD                   Build operator (default: true)

Examples:
    # Run with defaults
    $0

    # Run with custom API port
    $0 --api-port 9090

    # Use a custom gRPC server address
    $0 --grpc-server-address=localhost:50052

    # Skip CRD installation and build
    $0 --skip-crds --skip-build

    # Using environment variables
    API_PORT=9090 $0
EOF
}

# Parse command line arguments
while [[ $# -gt 0 ]]; do
    case $1 in
        -h|--help)
            usage
            exit 0
            ;;
        -p|--api-port)
            API_PORT="$2"
            shift 2
            ;;
        -m|--metrics)
            METRICS_ADDR="$2"
            shift 2
            ;;
        --grpc-server-address)
            if [[ -z "${2:-}" ]]; then
                print_error "Missing value for --grpc-server-address"
                exit 1
            fi
            GRPC_SERVER_ADDR="$2"
            shift 2
            ;;
        --grpc-server-address=*)
            GRPC_SERVER_ADDR="${1#*=}"
            if [[ -z "$GRPC_SERVER_ADDR" ]]; then
                print_error "Missing value for --grpc-server-address"
                exit 1
            fi
            shift
            ;;
        -H|--health)
            HEALTH_PROBE_ADDR="$2"
            shift 2
            ;;
        --skip-crds)
            INSTALL_CRDS=false
            shift
            ;;
        --skip-build)
            BUILD=false
            shift
            ;;
        *)
            print_error "Unknown option: $1"
            usage
            exit 1
            ;;
    esac
done

# Run main
main