import unittest
import base64
import importlib
import sys
import types
from types import SimpleNamespace
from unittest.mock import Mock, patch

from generated import dataprovider_pb2
from cluster_objects import list_object_page


class FakeCore:
    def __init__(self):
        self.calls = []

    def list_namespaced_pod(self, namespace, **kwargs):
        self.calls.append(("pods", namespace, kwargs))
        return SimpleNamespace(items=[SimpleNamespace(
            metadata=SimpleNamespace(name="web-0", namespace=namespace, labels={"app": "web"}, annotations={"secret": "hidden"}),
            spec=SimpleNamespace(containers=[SimpleNamespace(name="main", image="private")]),
        )], metadata=SimpleNamespace(_continue="next-page"))

    def list_namespaced_service(self, namespace, **kwargs):
        self.calls.append(("services", namespace, kwargs))
        return SimpleNamespace(items=[SimpleNamespace(
            metadata=SimpleNamespace(name="frontend", namespace=namespace, labels={"tier": "public"}),
            spec=SimpleNamespace(selector={"app": "web"}),
        )], metadata=SimpleNamespace(_continue=""))


class FakeCustom:
    def list_cluster_custom_object(self, group, version, plural, **kwargs):
        assert (group, version, plural) == ("kubevirt.io", "v1", "virtualmachineinstances")
        assert kwargs == {"limit": 25}
        return {"items": [{"metadata": {"name": "demo-vm", "namespace": "team-a", "labels": {"app": "demo"}}}],
                "metadata": {"continue": ""}}


class ClusterObjectPageTests(unittest.TestCase):
    def test_advertised_core_resource_kinds_return_metadata(self):
        cases = [
            ("namespaces", "list_namespace", "", False),
            ("nodes", "list_node", "", False),
            ("pvcs", "list_namespaced_persistent_volume_claim", "team-a", False),
            ("serviceaccounts", "list_service_account_for_all_namespaces", "", True),
        ]
        for resource, method_name, namespace, all_namespaces in cases:
            with self.subTest(resource=resource):
                method = Mock(return_value=SimpleNamespace(
                    items=[SimpleNamespace(metadata=SimpleNamespace(
                        name="target", namespace=namespace, labels={"app": "demo"},
                    ))],
                    metadata=SimpleNamespace(_continue=""),
                ))
                core = SimpleNamespace(**{method_name: method})

                page = list_object_page(core, None, resource, namespace, all_namespaces, "")

                if namespace:
                    method.assert_called_once_with(namespace, limit=25)
                else:
                    method.assert_called_once_with(limit=25)
                self.assertEqual(page.items[0].name, "target")
                self.assertEqual(dict(page.items[0].labels), {"app": "demo"})

    def test_pod_page_returns_only_option_metadata_and_continue_token(self):
        core = FakeCore()
        page = list_object_page(core, None, "pods", "team-a", False, "previous")

        self.assertEqual(core.calls, [("pods", "team-a", {"limit": 25, "_continue": "previous"})])
        self.assertEqual(page.continue_token, "next-page")
        self.assertEqual(page.items[0].name, "web-0")
        self.assertEqual(page.items[0].labels["app"], "web")
        self.assertEqual(list(page.items[0].container_names), ["main"])
        self.assertNotIn("hidden", str(page))
        self.assertNotIn("private", str(page))

    def test_service_selector_is_projected(self):
        core = FakeCore()
        page = list_object_page(core, None, "services", "team-a", False, "")

        self.assertEqual(dict(page.items[0].service_selector), {"app": "web"})
        self.assertEqual(page.continue_token, "")

    def test_rejects_unknown_resource_without_api_call(self):
        with self.assertRaises(ValueError):
            list_object_page(FakeCore(), None, "secrets", "", False, "")

    def test_vmi_page_uses_custom_resource_api(self):
        page = list_object_page(FakeCore(), FakeCustom(), "vmi", "", True, "")
        self.assertEqual(page.items[0].name, "demo-vm")
        self.assertEqual(page.items[0].namespace, "team-a")

    def test_missing_vmi_crd_returns_empty_page(self):
        from kubernetes.client.exceptions import ApiException

        k8s = types.ModuleType("krkn_lib.k8s")
        k8s.KrknKubernetes = object
        with patch.dict(sys.modules, {"krkn_lib": types.ModuleType("krkn_lib"), "krkn_lib.k8s": k8s}):
            server = importlib.import_module("server")
        request = dataprovider_pb2.ListClusterObjectsRequest(
            kubeconfig_base64=base64.b64encode(b"apiVersion: v1\n").decode(),
            resource="vmi", namespace="team-a",
        )
        api_client = SimpleNamespace(close=lambda: None)
        with patch("kubernetes.config.new_client_from_config", return_value=api_client), \
             patch("kubernetes.client.CoreV1Api"), patch("kubernetes.client.CustomObjectsApi"), \
             patch.object(server, "list_object_page", side_effect=ApiException(status=404)):
            response = server.DataProviderServicer().ListClusterObjects(request, None)
        self.assertEqual(list(response.items), [])


if __name__ == "__main__":
    unittest.main()
