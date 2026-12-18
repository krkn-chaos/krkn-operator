"""Unit tests for krkn-operator-data-provider ExecuteKubectl command validation."""

import importlib
import importlib.util
import sys
import types
import unittest
from pathlib import Path
from types import SimpleNamespace


def _load_server_module():
    server_dir = Path(__file__).resolve().parent
    server_path = server_dir / "server.py"
    if str(server_dir) not in sys.path:
        sys.path.insert(0, str(server_dir))

    try:
        importlib.import_module("grpc")
    except ImportError:
        grpc_stub = types.ModuleType("grpc")
        grpc_stub.__version__ = "1.86.0"
        grpc_stub.StatusCode = SimpleNamespace(
            DEADLINE_EXCEEDED="DEADLINE_EXCEEDED",
            NOT_FOUND="NOT_FOUND",
            INVALID_ARGUMENT="INVALID_ARGUMENT",
            INTERNAL="INTERNAL",
            PERMISSION_DENIED="PERMISSION_DENIED",
            UNAVAILABLE="UNAVAILABLE",
        )
        sys.modules["grpc"] = grpc_stub

    try:
        importlib.import_module("generated.dataprovider_pb2_grpc")
    except Exception:
        gen_pkg = sys.modules.get("generated") or types.ModuleType("generated")
        pb2 = sys.modules.get("generated.dataprovider_pb2")
        if pb2 is None:
            pb2 = types.ModuleType("generated.dataprovider_pb2")
            pb2.ExecuteKubectlResponse = lambda **kwargs: SimpleNamespace(**kwargs)
            pb2.GetNodesResponse = lambda **kwargs: SimpleNamespace(**kwargs)
            pb2.ListClusterObjectsResponse = lambda **kwargs: SimpleNamespace(**kwargs)
            sys.modules["generated.dataprovider_pb2"] = pb2
        pb2_grpc = types.ModuleType("generated.dataprovider_pb2_grpc")
        pb2_grpc.DataProviderServiceServicer = object
        gen_pkg.dataprovider_pb2 = pb2
        gen_pkg.dataprovider_pb2_grpc = pb2_grpc
        sys.modules["generated"] = gen_pkg
        sys.modules["generated.dataprovider_pb2_grpc"] = pb2_grpc

    try:
        importlib.import_module("krkn_lib.k8s")
    except ImportError:
        krkn_lib_pkg = types.ModuleType("krkn_lib")
        krkn_k8s_pkg = types.ModuleType("krkn_lib.k8s")
        krkn_k8s_pkg.KrknKubernetes = object
        sys.modules["krkn_lib"] = krkn_lib_pkg
        sys.modules["krkn_lib.k8s"] = krkn_k8s_pkg

    try:
        importlib.import_module("cluster_objects")
    except ImportError:
        cluster_objects_stub = types.ModuleType("cluster_objects")
        cluster_objects_stub.list_object_page = lambda *args, **kwargs: None
        sys.modules["cluster_objects"] = cluster_objects_stub

    spec = importlib.util.spec_from_file_location("dp_server", server_path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


SERVER_MOD = _load_server_module()


class BuildKubectlCommandTests(unittest.TestCase):
    def _req(self, **overrides):
        defaults = {
            "command": "kubectl",
            "subcommand": "get",
            "args": ["pods"],
            "flags": {},
            "boolean_flags": [],
        }
        defaults.update(overrides)
        return SimpleNamespace(**defaults)

    def test_binds_flag_values_as_single_argv_elements(self):
        cmd = SERVER_MOD.build_kubectl_command(
            self._req(
                flags={"n": "default", "output": "yaml"},
                boolean_flags=["A", "show-labels"],
            ),
            "/tmp/test.kubeconfig",
        )
        self.assertEqual(
            cmd,
            [
                "kubectl",
                "get",
                "pods",
                "-n=default",
                "--output=yaml",
                "-A",
                "--show-labels",
                "--kubeconfig=/tmp/test.kubeconfig",
            ],
        )

    def test_allows_negative_tail_count(self):
        cmd = SERVER_MOD.build_kubectl_command(
            self._req(subcommand="logs", args=["nginx"], flags={"tail": "-1"}),
            "/tmp/test.kubeconfig",
        )
        self.assertIn("--tail=-1", cmd)

    def test_allows_empty_subcommand_for_help(self):
        cmd = SERVER_MOD.build_kubectl_command(
            self._req(subcommand="", args=[]),
            "/tmp/test.kubeconfig",
        )
        self.assertEqual(cmd, ["kubectl", "--kubeconfig=/tmp/test.kubeconfig"])

    def test_allows_empty_subcommand_with_help_flag(self):
        cmd = SERVER_MOD.build_kubectl_command(
            self._req(subcommand="", args=[], boolean_flags=["help"]),
            "/tmp/test.kubeconfig",
        )
        self.assertEqual(cmd, ["kubectl", "--help", "--kubeconfig=/tmp/test.kubeconfig"])

    def test_allows_safe_output_formats(self):
        cmd = SERVER_MOD.build_kubectl_command(
            self._req(flags={"o": "jsonpath={.items[0].metadata.name}"}),
            "/tmp/test.kubeconfig",
        )
        self.assertIn("-o=jsonpath={.items[0].metadata.name}", cmd)

    def test_rejects_impersonation_and_smuggled_flags(self):
        bad_requests = [
            self._req(command="bash"),
            self._req(subcommand="delete"),
            self._req(subcommand="", args=["delete", "pod", "foo"]),
            self._req(subcommand="", flags={"namespace": "default"}),
            self._req(subcommand="", boolean_flags=["all-namespaces"]),
            self._req(args=["--as=system:admin"]),
            self._req(args=["pods\nFAKE LOG LINE"]),
            self._req(flags={"as": "system:admin"}),
            self._req(flags={"as-group": "system:masters"}),
            self._req(flags={"show-labels": "--as=system:admin"}),
            self._req(flags={"namespace": "--as=system:admin"}),
            self._req(flags={"tail": "-s"}),
            self._req(flags={"o": "custom-columns-file=/etc/passwd"}),
            self._req(flags={"output": "go-template-file=/etc/passwd"}),
            self._req(flags={"output": "jsonpath-file=/etc/passwd"}),
            self._req(flags={"server": "https://evil.example:6443"}),
            self._req(flags={"all-namespaces": "false"}, boolean_flags=["A"]),
            self._req(flags={"n": "default", "namespace": "kube-system"}),
            self._req(boolean_flags=["raw"]),
            self._req(boolean_flags=["watch"]),
        ]
        for req in bad_requests:
            with self.assertRaises(SERVER_MOD.CommandValidationError) as ctx:
                SERVER_MOD.build_kubectl_command(req, "/tmp/test.kubeconfig")
            self.assertNotIn("\n", str(ctx.exception))
            self.assertNotIn("\r", str(ctx.exception))

    def test_execute_kubectl_maps_validation_vs_internal_errors(self):
        servicer = SERVER_MOD.DataProviderServicer()

        class FakeContext:
            def __init__(self):
                self.code = None
                self.details = None

            def set_code(self, code):
                self.code = code

            def set_details(self, details):
                self.details = details

        # Validation error maps strictly to INVALID_ARGUMENT / not_permitted.
        ctx_invalid = FakeContext()
        resp_invalid = servicer.ExecuteKubectl(
            SimpleNamespace(
                kubeconfig_base64="YXBpVmVyc2lvbjogdjEK",
                command="kubectl",
                subcommand="get",
                args=["pods"],
                flags={"as": "system:admin"},
                boolean_flags=[],
                timeout_seconds=10,
            ),
            ctx_invalid,
        )
        self.assertEqual(ctx_invalid.code, "INVALID_ARGUMENT")
        self.assertEqual(resp_invalid.error, "not_permitted")

        # Non-UTF-8 decoded kubeconfig raises UnicodeDecodeError (ValueError subclass), not CommandValidationError.
        ctx_internal = FakeContext()
        resp_internal = servicer.ExecuteKubectl(
            SimpleNamespace(
                kubeconfig_base64="////",
                command="kubectl",
                subcommand="get",
                args=["pods"],
                flags={},
                boolean_flags=[],
                timeout_seconds=10,
            ),
            ctx_internal,
        )
        self.assertEqual(ctx_internal.code, "INTERNAL")
        self.assertEqual(resp_internal.error, "execution_error")


if __name__ == "__main__":
    unittest.main()
