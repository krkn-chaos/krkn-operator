#!/bin/bash
# setup-dev.sh
# Script to set up the local development environment and starts the gRPC data provider server.

set -euo pipefail

# Colors for output
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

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

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

VENV_DIR="venv-dev"
PYTHON="${PYTHON:-python3.11}"

print_info "==> Checking Python version..."

if ! command -v "$PYTHON" >/dev/null 2>&1; then
    print_error "Error: Python 3.11 is required but was not found."
    print_info "Install Python 3.11 or set PYTHON to its executable."
    exit 1
fi

PYTHON_VERSION="$("$PYTHON" -c 'import sys; print(f"{sys.version_info.major}.{sys.version_info.minor}")')"

print_info "Found Python $PYTHON_VERSION."

if ! "$PYTHON" -c 'import sys; sys.exit(0 if sys.version_info >= (3, 11) else 1)'; then
    print_error "Error: Python 3.11 or later is required. Found $PYTHON_VERSION."
    exit 1
fi

print_info "==> Creating virtual environment..."

if [ ! -d "$VENV_DIR" ]; then
    "$PYTHON" -m venv "$VENV_DIR"
else
    print_warning "Virtual environment already exists. Reusing it."
fi

VENV_PYTHON="$VENV_DIR/bin/python"
PIP="$VENV_PYTHON -m pip"

print_info "==> Upgrading pip..."
"$VENV_PYTHON" -m pip install --upgrade pip

print_info "==> Installing gRPC dependencies..."
"$VENV_PYTHON" -m pip install "grpcio>=1.60.0" "grpcio-tools>=1.60.0"

print_info "==> Installing krkn-lib..."
"$VENV_PYTHON" -m pip install "git+https://github.com/krkn-chaos/krkn-lib.git@init_from_string"

print_info "==> Checking generated gRPC stubs..."

STUBS=(
    "generated/dataprovider_pb2.py"
    "generated/dataprovider_pb2.pyi"
    "generated/dataprovider_pb2_grpc.py"
)

MISSING_STUBS=false

for stub in "${STUBS[@]}"; do
    if [ ! -f "$stub" ]; then
        MISSING_STUBS=true
        break
    fi
done

if [ "$MISSING_STUBS" = true ]; then
    print_warning "Generated stubs are missing. Regenerating..."

    mkdir -p generated

    "$VENV_PYTHON" -m grpc_tools.protoc -I../proto --python_out=generated --pyi_out=generated --grpc_python_out=generated ../proto/dataprovider.proto

    # Fix the generated import to use the package-relative path.
    "$VENV_PYTHON" - <<'PY'
from pathlib import Path

grpc_file = Path("generated/dataprovider_pb2_grpc.py")
content = grpc_file.read_text()

content = content.replace(
    "import dataprovider_pb2 as dataprovider__pb2",
    "from . import dataprovider_pb2 as dataprovider__pb2",
)

grpc_file.write_text(content)
PY
else
    print_info "Generated gRPC stubs already exist."
fi

echo ""
print_info "==> Setup completed successfully!"
print_info "==> Starting gRPC server on port 50051..."
echo ""

exec "$VENV_PYTHON" server.py
