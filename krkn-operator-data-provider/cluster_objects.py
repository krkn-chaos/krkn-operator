"""Small, paginated Kubernetes object view used by scenario suggestions."""

from generated import dataprovider_pb2


_CORE_METHODS = {
    "namespaces": ("list_namespace", None),
    "nodes": ("list_node", None),
    "pods": ("list_namespaced_pod", "list_pod_for_all_namespaces"),
    "services": ("list_namespaced_service", "list_service_for_all_namespaces"),
    "pvcs": ("list_namespaced_persistent_volume_claim", "list_persistent_volume_claim_for_all_namespaces"),
    "serviceaccounts": ("list_namespaced_service_account", "list_service_account_for_all_namespaces"),
}
_NAMESPACED = {"pods", "services", "pvcs", "vmi", "serviceaccounts"}


def _value(item, key, default=None):
    if isinstance(item, dict):
        return item.get(key, default)
    return getattr(item, key, default)


def list_object_page(core, custom, resource, namespace, all_namespaces, continue_token):
    """Read one 25 object page and discard unrelated Kubernetes fields."""
    if resource not in _CORE_METHODS and resource != "vmi":
        raise ValueError("Unsupported resource")
    namespaced = resource in _NAMESPACED
    if namespaced and bool(namespace) == bool(all_namespaces):
        raise ValueError("Exactly one namespace scope is required")
    if not namespaced and (namespace or all_namespaces):
        raise ValueError("Namespace scope is invalid")

    options = {"limit": 25}
    if continue_token:
        options["_continue"] = continue_token
    if resource == "vmi":
        method = custom.list_cluster_custom_object if all_namespaces else custom.list_namespaced_custom_object
        args = ("kubevirt.io", "v1", "virtualmachineinstances") if all_namespaces else (
            "kubevirt.io", "v1", namespace, "virtualmachineinstances")
        page = method(*args, **options)
    else:
        namespaced_method, all_method = _CORE_METHODS[resource]
        method = getattr(core, all_method if all_namespaces else namespaced_method)
        page = method(**options) if all_namespaces or not namespaced else method(namespace, **options)

    items = []
    for item in _value(page, "items", []):
        metadata = _value(item, "metadata", {})
        spec = _value(item, "spec", {})
        containers = _value(spec, "containers", []) or []
        selector = _value(spec, "selector", {}) if resource == "services" else {}
        items.append(dataprovider_pb2.ClusterObject(
            name=_value(metadata, "name", "") or "",
            namespace=_value(metadata, "namespace", "") or "",
            labels=_value(metadata, "labels", {}) or {},
            container_names=[_value(container, "name", "") for container in containers if _value(container, "name", "")],
            service_selector=selector or {},
        ))
    page_metadata = _value(page, "metadata", {})
    return dataprovider_pb2.ListClusterObjectsResponse(
        items=items, continue_token=_value(page_metadata, "_continue", "") or _value(page_metadata, "continue", "") or "",
    )
