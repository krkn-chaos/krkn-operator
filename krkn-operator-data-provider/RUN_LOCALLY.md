# Running gRPC Data Provider Locally for Development

## Prerequisites

- Python 3.11+ (required by krkn-lib)
- kubectl or oc CLI installed and in PATH

## Setup

### 1. Create Virtual Environment (Python 3.11)

```bash
cd krkn-operator-data-provider

# Create venv with Python 3.11
python3.11 -m venv venv-dev

# Activate venv
source venv-dev/bin/activate

# Upgrade pip
pip install --upgrade pip
```

### 2. Install Dependencies

```bash
# Install dependencies
pip install "grpcio>=1.60.0" "grpcio-tools>=1.60.0"

# Install krkn-lib (requires Python 3.11+)
pip install git+https://github.com/krkn-chaos/krkn-lib.git@init_from_string
```

### 3. Verify Generated Stubs

The Python stubs should already be generated in `generated/`:

```bash
ls -la generated/
# Should see: dataprovider_pb2.py, dataprovider_pb2.pyi, dataprovider_pb2_grpc.py
```

If missing, regenerate:

```bash
python3.11 -m grpc_tools.protoc \
  -I../proto \
  --python_out=generated \
  --pyi_out=generated \
  --grpc_python_out=generated \
  ../proto/dataprovider.proto

# Fix imports to use the package-relative module path.
python3.11 -c "
from pathlib import Path

stub = Path('generated/dataprovider_pb2_grpc.py')
content = stub.read_text()
content = content.replace(
    'import dataprovider_pb2',
    'from . import dataprovider_pb2'
)
stub.write_text(content)
"
```

### 4. Start gRPC Server

```bash
# Make sure venv is activated
source venv-dev/bin/activate

# Start server (listens on localhost:50051)
python server.py
```

You should see:

```
INFO - Starting gRPC server on [::]:50051
INFO - gRPC server started successfully
```

## Troubleshooting

### Error: "no module named 'krkn_lib'"

```bash
# Make sure venv-dev is activated
source venv-dev/bin/activate

# Reinstall krkn-lib
pip install git+https://github.com/krkn-chaos/krkn-lib.git@init_from_string
```

### Error: "Command not found: kubectl"

The gRPC server executes kubectl/oc via subprocess. Make sure they're in your PATH:

```bash
which kubectl
# Should show: /usr/local/bin/kubectl (or similar)

which oc
# Should show: /usr/local/bin/oc (or similar)
```

If not installed:

```bash
# macOS
brew install kubectl

# or download oc CLI from OpenShift
```

### Error: "failed to connect to gRPC server"

Check that gRPC server is running:

```bash
# Should show: python server.py listening on port 50051
lsof -i :50051
```

Check operator logs:

```bash
# If running with make run, check terminal output
# Look for: "Failed to connect to gRPC server: localhost:50051"
```

## PyCharm Configuration

### Run Configuration for gRPC Server

1. **Create new Python configuration**:
   - Script path: `/path/to/krkn-operator-data-provider/server.py`
   - Python interpreter: venv-dev (Python 3.11)
   - Working directory: `/path/to/krkn-operator-data-provider`

2. **Environment variables** (optional):
   - `GRPC_PORT=50051`
   - `LOG_LEVEL=DEBUG` (for verbose logging)

3. **Run**:
   - Click Run → Should see "Starting gRPC server on [::]:50051"

### Debug gRPC Server in PyCharm

1. Set breakpoints in `server.py` (e.g., in `ExecuteKubectl` method)
2. Click Debug instead of Run
3. Make API call from frontend or curl
4. Debugger will stop at breakpoint

## Cleanup

When done testing:

```bash
# Stop gRPC server (Ctrl+C)
# Stop operator (Ctrl+C)
# Deactivate venv
deactivate

# Revert any changes to main.go if you modified it
git checkout cmd/main.go
```

## Notes

- **Do not commit** venv-dev/ (already in .gitignore)
- **Do not commit** temporary changes to main.go for GRPC_SERVER_ADDR
- **Use environment variable** for configuration instead of code changes
- **kubectl/oc must be in PATH** for command execution to work
- **Python 3.11+ required** for krkn-lib compatibility
