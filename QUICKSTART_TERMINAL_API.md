# Quick Start - Terminal API Local Testing

## 🚀 Setup in 3 Steps

### 1. Setup gRPC Server

The terminal API requires the local gRPC data provider to be running on `localhost:50051`.

**First-time setup:**

From the repository root, run:

```bash
cd krkn-operator-data-provider

# Set up the Python environment, install dependencies, verify the generated gRPC stubs, and start the server.
./setup-dev.sh
```
The script automatically creates the virtual environment, installs the required dependencies, verifies the generated gRPC stubs, and starts the gRPC server.

For manual setup instructions, refer to [RUN_LOCALLY.md](krkn-operator-data-provider/RUN_LOCALLY.md)

**For subsequent runs:**
Once the initial setup is complete, activate the existing virtual environment and start the server:

```bash
cd krkn-operator-data-provider

# Activate the virtual environment
source venv-dev/bin/activate

# Start the gRPC server
python server.py
```

You should see:

```text
INFO - Starting gRPC server on [::]:50051
INFO - gRPC server started successfully
```

**Keep this terminal open!**

### 2. Run Operator (new terminal)

**Prerequisite:** Ensure a Kubernetes cluster is already running and accessible through your current kubeconfig context. The operator will use this cluster to install/manage its resources and interact with Kubernetes.

**First-time setup:**
From the repository root:

```bash
# Start the operator locally
./start_operator.sh
```

The `start_operator.sh` script handles the required setup, including CRD installation, namespace creation, supporting resources, and starting the operator.

**For subsequent runs:**
From the repository root:

```bash
./start_operator.sh --skip-crds
```

You should see logs similar to:

```text
INFO  gRPC server address  {"address": "localhost:50051"}
INFO  🌐 Starting REST API server (waiting for JWT secret to be ready)
```

You should see logs similar to:

**Keep this terminal open!**

**Note:** The operator connects to the gRPC data provider at `localhost:50051` by default. Ensure the provider is running on the same address. To use a different address, set `GRPC_SERVER_ADDR` before running `start_operator.sh` (e.g., `GRPC_SERVER_ADDR=localhost:50052 ./start_operator.sh`).

### 3. Test the API (new terminal)

First, create a test user and get a JWT token:

```bash
# Register admin user (first registered user must have role "admin")
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"userId":"admin@local.dev","password":"Admin1234!","name":"Admin","surname":"User","role":"admin"}'

# Login to get JWT token
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"userId":"admin@local.dev","password":"Admin1234!"}'

# Save the token
export TOKEN="<paste-token-here>"
```

Register the cluster selected by your current kubeconfig. Cluster registration is required only once per cluster name. Subsequent attempts to register a cluster with the same name will return a conflict response.
```bash
KUBECONFIG_B64="$(kubectl config view --raw --minify | base64 | tr -d '\n')"
jq -n --arg kubeconfig "$KUBECONFIG_B64" \
  '{clusterName:"local-cluster",secretType:"kubeconfig",kubeconfig:$kubeconfig}' |
  curl -fsS -X POST http://localhost:8080/api/v1/operator/targets \
    -H "Content-Type: application/json" \
    -H "Authorization: Bearer $TOKEN" \
    --data-binary @-

# Get a KrknTargetRequest UUID: Create a discovery request; THIS UUID is for the terminal API.
UUID="$(curl -fsS -X POST http://localhost:8080/api/v1/targets -H "Authorization: Bearer $TOKEN" | jq -r '.uuid')"

# Wait until the request contains the registered cluster.
kubectl get krkntargetrequest "$UUID" -n krkn-operator-system -o jsonpath='{.status.targetData.krkn-operator}'
```

Test terminal command:

```bash
curl -X POST http://localhost:8080/api/v1/terminal \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $TOKEN" \
  -d '{
    "cluster_id": "local-cluster",
    "uuid": "'$UUID'",
    "command": "kubectl get pods -n default"
  }' | jq
```

Expected output:

```json
{
  "stdout_base64": "TkFNRSAgICAgICAgICAgICAgICAgICAgUkVBRFkgICBTVEFUVVMgICAgUkVTVEFSVFMgICBBR0U=...",
  "stderr_base64": "",
  "exit_code": 0,
  "error": "",
  "message": ""
}
```

Decode the output:

```bash
# Decode stdout
echo "TkFNRSAgICAgICAgICAgICAgICAgICAgUkVBRFkgICBTVEFUVVMgICAgUkVTVEFSVFMgICBBR0U=" | base64 -d
```

## 🧪 Automated Testing

# Register admin user (first registered user must have role "admin")
curl -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"userId":"admin@local.dev","password":"Admin1234!","name":"Admin","surname":"User","role":"admin"}'

Use the test script:

```bash
cd krkn-operator-data-provider

# Run tests
./test-terminal-api.sh
```

## 🐛 PyCharm Setup

### Run Configuration

1. **File → Settings → Project → Python Interpreter**
   - Add interpreter → Existing → Browse to `krkn-operator-data-provider/venv-dev/bin/python`

2. **Run → Edit Configurations → + → Python**
   - Name: "gRPC Data Provider"
   - Script path: `/path/to/krkn-operator-data-provider/server.py`
   - Python interpreter: venv-dev (Python 3.11)
   - Working directory: `/path/to/krkn-operator-data-provider`

3. **Click Run** (green play button)

## Development Workflow

```bash
# Terminal 1: gRPC Server (PyCharm or command line)
cd krkn-operator-data-provider
source venv-dev/bin/activate
python server.py

# Terminal 2: Operator
# From repositroy root
export GRPC_SERVER_ADDR=localhost:50051
./start_operator.sh --skip-crds

# Terminal 3: Frontend (if needed)
cd krkn-operator-console
npm run dev

# Terminal 4: Test API calls
curl -X POST http://localhost:8080/api/v1/terminal ...
```

### Debugging

1. Set breakpoint in `server.py` (e.g., line 94 in `ExecuteKubectl`)
2. Click Debug (bug icon)
3. Make API call from terminal or frontend
4. Debugger stops at breakpoint

## 📊 What's Running?

```
┌─────────────────────────────────────────────┐
│  Terminal 1: gRPC Server (Python)          │
│  Port: localhost:50051                      │
│  Executes kubectl/oc commands               │
└─────────────────────────────────────────────┘
                    ↑
                    │ gRPC calls
                    │
┌─────────────────────────────────────────────┐
│  Terminal 2: Operator (Go)                 │
│  Port: localhost:8080 (REST API)            │
│  Handles HTTP requests, JWT auth, etc.      │
└─────────────────────────────────────────────┘
                    ↑
                    │ HTTP POST /api/v1/terminal
                    │
┌─────────────────────────────────────────────┐
│  Terminal 3 or Frontend: Client            │
│  Makes REST API calls                       │
└─────────────────────────────────────────────┘
```

## 🔥 Common Issues

### "failed to connect to gRPC server"

**Check**: gRPC server running?

```bash
lsof -i :50051
# Should show: python server.py
```

**Fix**: Start gRPC server in terminal 1

### "Command not found: kubectl"

**Check**: kubectl in PATH?

```bash
which kubectl
```

**Fix**: Install kubectl

```bash
brew install kubectl
```

### "Target request with UUID not found"

**Check**: Valid UUID?

```bash
kubectl get krkntargetrequests -n krkn-operator-system
```

**Fix**: Use a valid UUID from the list

### "401 Unauthorized"

**Check**: Valid JWT token?

**Fix**: Login again and update TOKEN variable

```bash
curl -X POST http://localhost:8080/api/v1/auth/login \
  -H "Content-Type: application/json" \
  -d '{"username":"admin","password":"admin"}'

export TOKEN="<new-token>"
```

## 📖 More Details

- **Full setup guide**: `krkn-operator-data-provider/RUN_LOCALLY.md`
- **API documentation**: `TERMINAL_API.md`
- **Frontend tasks**: `bd list -l project:krkn-operator-console -l created-by:krkn-operator`

## ✅ Ready to Code!

Now you can:
- Modify gRPC server code and restart
- Debug with breakpoints in PyCharm
- Test changes immediately without Docker rebuild
- Iterate quickly on terminal API features
