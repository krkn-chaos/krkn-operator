#!/usr/bin/env python3
"""
krkn-operator-data-provider
gRPC server that provides data from Kubernetes clusters using krkn-lib
"""

import base64
import binascii
import logging
import os
import subprocess
import tempfile
from concurrent import futures

# Disable gRPC and glog warnings BEFORE importing grpc
os.environ['GRPC_VERBOSITY'] = 'ERROR'
os.environ['GRPC_TRACE'] = ''
os.environ['GRPC_GO_LOG_VERBOSITY_LEVEL'] = '999'
os.environ['GRPC_GO_LOG_SEVERITY_LEVEL'] = 'ERROR'
# Disable glog (used by kubectl client-go)
os.environ['GLOG_logtostderr'] = '0'
os.environ['GLOG_v'] = '0'
os.environ['GLOG_stderrthreshold'] = '3'  # Only FATAL

import grpc
from generated import dataprovider_pb2, dataprovider_pb2_grpc
from krkn_lib.k8s import KrknKubernetes
from cluster_objects import list_object_page


# Configure logging
logging.basicConfig(
    level=logging.INFO,
    format='%(asctime)s - %(name)s - %(levelname)s - %(message)s'
)
logger = logging.getLogger(__name__)


ALLOWED_COMMANDS = frozenset({"kubectl", "oc"})
ALLOWED_SUBCOMMANDS = frozenset({
    "get",
    "describe",
    "logs",
    "top",
    "explain",
    "version",
    "api-resources",
    "api-versions",
    "cluster-info",
})
ALLOWED_VALUE_FLAGS = frozenset({
    "L",
    "api-group",
    "api-version",
    "c",
    "categories",
    "chunk-size",
    "container",
    "field-selector",
    "l",
    "label-columns",
    "limit-bytes",
    "max-log-requests",
    "n",
    "namespace",
    "o",
    "output",
    "selector",
    "since",
    "since-time",
    "sort-by",
    "subresource",
    "tail",
    "verbs",
})
ALLOWED_BOOLEAN_FLAGS = frozenset({
    "A",
    "all",
    "all-containers",
    "all-namespaces",
    "cached",
    "client",
    "containers",
    "h",
    "help",
    "ignore-errors",
    "ignore-not-found",
    "namespaced",
    "no-headers",
    "p",
    "prefix",
    "previous",
    "recursive",
    "short",
    "show-events",
    "show-kind",
    "show-labels",
    "show-managed-fields",
    "sum",
    "timestamps",
    "use-protocol-buffers",
})


CANONICAL_FLAG_ALIASES = {
    "A": "all-namespaces",
    "L": "label-columns",
    "c": "container",
    "h": "help",
    "l": "selector",
    "n": "namespace",
    "o": "output",
    "p": "previous",
}
ALLOWED_OUTPUT_FORMATS = frozenset({"json", "yaml", "wide", "name"})
ALLOWED_OUTPUT_PREFIXES = ("custom-columns=", "go-template=", "jsonpath=")


def _canonical_flag_name(key):
    return CANONICAL_FLAG_ALIASES.get(key, key)


def _is_allowed_output_format(value):
    if value in ALLOWED_OUTPUT_FORMATS:
        return True
    return any(value.startswith(prefix) and len(value) > len(prefix) for prefix in ALLOWED_OUTPUT_PREFIXES)


def _is_negative_integer(value):
    return len(value) >= 2 and value.startswith("-") and value[1:].isdigit()


def _is_safe_flag_value(key, value):
    if any(ch in value for ch in ("\x00", "\r", "\n")):
        return False
    trimmed = value.strip()
    if not trimmed:
        return False
    if _canonical_flag_name(key) == "output":
        return _is_allowed_output_format(trimmed)
    if trimmed.startswith("-"):
        return key == "tail" and _is_negative_integer(trimmed)
    return True


class CommandValidationError(ValueError):
    """Raised when an ExecuteKubectl request fails read-only command validation."""


def build_kubectl_command(request, kubeconfig_path):
    """Build a validated argv list for kubectl/oc without shell interpolation.

    Raises:
        CommandValidationError: If the command is outside allowed binaries, uses
            a disallowed subcommand (or supplies args/non-help flags without a
            subcommand), passes empty/dash-prefixed/multiline positional args,
            uses disallowed/conflicting flags, or passes unsafe/file-backed values.
    """
    if request.command not in ALLOWED_COMMANDS:
        raise CommandValidationError("command is not permitted")

    if not request.subcommand:
        if request.args or request.flags or any(flag not in ("h", "help") for flag in request.boolean_flags):
            raise CommandValidationError("empty subcommand only permits bare help")
        cmd = [request.command]
        for flag in request.boolean_flags:
            prefix = "-" if len(flag) == 1 else "--"
            cmd.append(f"{prefix}{flag}")
        cmd.append(f"--kubeconfig={kubeconfig_path}")
        return cmd

    if request.subcommand not in ALLOWED_SUBCOMMANDS:
        raise CommandValidationError("subcommand is not permitted")

    cmd = [request.command, request.subcommand]

    for arg in request.args:
        trimmed = arg.strip()
        if not trimmed or trimmed.startswith("-") or any(ch in arg for ch in ("\x00", "\r", "\n")):
            raise CommandValidationError("positional argument is not permitted")
        cmd.append(arg)

    seen_boolean = set()
    for flag in request.boolean_flags:
        if flag not in ALLOWED_BOOLEAN_FLAGS:
            raise CommandValidationError("boolean flag is not permitted")
        canon = _canonical_flag_name(flag)
        if canon in seen_boolean:
            raise CommandValidationError("duplicate boolean flag is not permitted")
        seen_boolean.add(canon)

    seen_valued = set()
    for key, value in request.flags.items():
        canon = _canonical_flag_name(key)
        if canon in seen_boolean or canon in seen_valued:
            raise CommandValidationError("conflicting or duplicate flag is not permitted")
        seen_valued.add(canon)

        if key in ALLOWED_BOOLEAN_FLAGS and key not in ALLOWED_VALUE_FLAGS:
            if value not in ("true", "false"):
                raise CommandValidationError("boolean flag does not accept arbitrary value")
        elif key not in ALLOWED_VALUE_FLAGS or not _is_safe_flag_value(key, value):
            raise CommandValidationError("flag or flag value is not permitted")
        prefix = "-" if len(key) == 1 else "--"
        # Bind flag and value in one argv element so boolean/short flags never reinterpret values as separate flags.
        cmd.append(f"{prefix}{key}={value}")

    for flag in request.boolean_flags:
        prefix = "-" if len(flag) == 1 else "--"
        cmd.append(f"{prefix}{flag}")

    cmd.append(f"--kubeconfig={kubeconfig_path}")
    return cmd


class DataProviderServicer(dataprovider_pb2_grpc.DataProviderServiceServicer):
    """Implementation of DataProviderService"""

    def GetNodes(self, request, context):
        """
        Get list of nodes from a Kubernetes cluster

        Args:
            request: GetNodesRequest containing kubeconfig in base64
            context: gRPC context

        Returns:
            GetNodesResponse containing list of node names
        """
        try:
            logger.info("Received GetNodes request")

            # Decode base64 kubeconfig
            kubeconfig_decoded = base64.b64decode(request.kubeconfig_base64).decode('utf-8')
            logger.debug("Kubeconfig decoded successfully")

            # Initialize KrknKubernetes with the kubeconfig string
            krkn_k8s = KrknKubernetes(kubeconfig_path="",kubeconfig_string=kubeconfig_decoded)
            logger.info("KrknKubernetes initialized successfully")

            # Get list of nodes
            nodes = krkn_k8s.list_nodes()
            logger.info(f"Retrieved {len(nodes)} nodes from cluster")

            # Return response
            response = dataprovider_pb2.GetNodesResponse(nodes=nodes)
            return response

        except Exception as e:
            logger.error(f"Error in GetNodes: {str(e)}", exc_info=True)
            context.set_code(grpc.StatusCode.INTERNAL)
            context.set_details(f"Failed to get nodes: {str(e)}")
            return dataprovider_pb2.GetNodesResponse()

    def ListClusterObjects(self, request, context):
        """Return one page of safe object metadata for cluster suggestions."""
        from kubernetes import client, config
        from kubernetes.client.exceptions import ApiException

        try:
            kubeconfig = base64.b64decode(request.kubeconfig_base64, validate=True).decode("utf-8")
            with tempfile.NamedTemporaryFile(mode="w", suffix=".kubeconfig") as config_file:
                config_file.write(kubeconfig)
                config_file.flush()
                api_client = config.new_client_from_config(config_file=config_file.name)
                try:
                    return list_object_page(
                        client.CoreV1Api(api_client), client.CustomObjectsApi(api_client),
                        request.resource, request.namespace, request.all_namespaces, request.continue_token,
                    )
                finally:
                    api_client.close()
        except (ValueError, UnicodeError, binascii.Error) as exc:
            context.abort(grpc.StatusCode.INVALID_ARGUMENT, str(exc))
        except ApiException as exc:
            if request.resource == "vmi" and exc.status == 404:
                return dataprovider_pb2.ListClusterObjectsResponse()
            code = grpc.StatusCode.PERMISSION_DENIED if exc.status in (401, 403) else grpc.StatusCode.UNAVAILABLE
            context.abort(code, "Cluster object lookup failed")
        except Exception:
            logger.exception("Cluster object lookup failed", extra={"resource": request.resource})
            context.abort(grpc.StatusCode.INTERNAL, "Cluster object lookup failed")

    def ExecuteKubectl(self, request, context):
        """
        Execute kubectl or oc command with read-only permissions

        Args:
            request: ExecuteKubectlRequest containing command details and kubeconfig
            context: gRPC context

        Returns:
            ExecuteKubectlResponse containing stdout/stderr in base64 and exit code
        """
        try:
            # Build validated command argv before writing kubeconfig or logging user-supplied tokens.
            build_kubectl_command(request, "")
            logger.info(f"Received ExecuteKubectl request: {request.command} {request.subcommand}")

            # Decode base64 kubeconfig
            kubeconfig_decoded = base64.b64decode(request.kubeconfig_base64).decode('utf-8')
            logger.debug("Kubeconfig decoded successfully")

            # Create temporary kubeconfig file (auto-deleted when context exits)
            with tempfile.NamedTemporaryFile(mode='w', delete=True, suffix='.kubeconfig') as kubeconfig_file:
                kubeconfig_file.write(kubeconfig_decoded)
                kubeconfig_file.flush()  # Ensure data is written to disk
                logger.debug(f"Temporary kubeconfig created at {kubeconfig_file.name}")

                # Build validated command argv
                cmd = build_kubectl_command(request, kubeconfig_file.name)

                logger.info(f"Executing command: {' '.join(cmd)}")

                # Set timeout (default 120 seconds)
                timeout_seconds = request.timeout_seconds if request.timeout_seconds > 0 else 120

                # Execute command (file exists during execution)
                result = subprocess.run(
                    cmd,
                    capture_output=True,
                    timeout=timeout_seconds
                )

                logger.info(f"Command completed with exit code {result.returncode}")

                # Encode stdout and stderr to base64
                stdout_base64 = base64.b64encode(result.stdout).decode('utf-8')
                stderr_base64 = base64.b64encode(result.stderr).decode('utf-8')

                # Return response
                response = dataprovider_pb2.ExecuteKubectlResponse(
                    stdout_base64=stdout_base64,
                    stderr_base64=stderr_base64,
                    exit_code=result.returncode,
                    error=""
                )
                return response
                # Temporary file is automatically deleted here when exiting 'with' block

        except subprocess.TimeoutExpired:
            logger.error(f"Command execution timed out after {timeout_seconds}s")
            context.set_code(grpc.StatusCode.DEADLINE_EXCEEDED)
            context.set_details("Command execution timed out")
            return dataprovider_pb2.ExecuteKubectlResponse(
                stdout_base64="",
                stderr_base64="",
                exit_code=-1,
                error="timeout"
            )

        except FileNotFoundError:
            logger.error(f"Command not found: {request.command}")
            context.set_code(grpc.StatusCode.NOT_FOUND)
            context.set_details(f"Command '{request.command}' not found")
            return dataprovider_pb2.ExecuteKubectlResponse(
                stdout_base64="",
                stderr_base64="",
                exit_code=-1,
                error="not_found"
            )

        except CommandValidationError as e:
            logger.warning(f"Rejected unsafe ExecuteKubectl request: {str(e)}")
            context.set_code(grpc.StatusCode.INVALID_ARGUMENT)
            context.set_details(str(e))
            return dataprovider_pb2.ExecuteKubectlResponse(
                stdout_base64="",
                stderr_base64="",
                exit_code=-1,
                error="not_permitted"
            )

        except Exception as e:
            logger.error(f"Error in ExecuteKubectl: {str(e)}", exc_info=True)
            context.set_code(grpc.StatusCode.INTERNAL)
            context.set_details(f"Failed to execute command: {str(e)}")
            return dataprovider_pb2.ExecuteKubectlResponse(
                stdout_base64="",
                stderr_base64="",
                exit_code=-1,
                error="execution_error"
            )


def serve(port=50051):
    """
    Start the gRPC server

    Args:
        port: Port to listen on (default: 50051)
    """
    server = grpc.server(futures.ThreadPoolExecutor(max_workers=10))
    dataprovider_pb2_grpc.add_DataProviderServiceServicer_to_server(
        DataProviderServicer(), server
    )

    server_address = f'[::]:{port}'
    server.add_insecure_port(server_address)

    logger.info(f"Starting gRPC server on {server_address}")
    server.start()
    logger.info("gRPC server started successfully")

    try:
        server.wait_for_termination()
    except KeyboardInterrupt:
        logger.info("Shutting down gRPC server...")
        server.stop(0)
        logger.info("gRPC server stopped")


if __name__ == '__main__':
    serve()
