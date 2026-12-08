/*
Copyright 2025.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

// mcpBackend write methods for saved-workflow CRUD and direct
// graph-run creation / graph-run cancellation.
//
// Every method dispatches the existing REST handler in-process with mcpClient
// claims (create/update/delete workflow, CreateGraphRun, DeleteSingleJob via
// CancelJob), so all operator validation — DAG validation, group assignment,
// owner-or-admin checks, per-target run permission — runs unchanged. The
// facade never relaxes a guard and never auto-retries a write.
//
// Error-mapping notes (verified against the dispatched handlers):
//   - CreateWorkflow renders a foreign-group assignment as 400 with the fixed
//     message "you can only assign files to your own group"; that is an
//     authorization denial, so it maps to forbidden.
//   - UpdateWorkflow/DeleteWorkflow render a non-owner mutation as 500 with
//     the fixed message "only the workflow owner or an admin can ..."; that
//     maps to forbidden. All other 500s stay internal.
//
// The direct graph-run create/cancel methods live in
// mcp_backend_graphrun_writes.go.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/krkn-chaos/krkn-operator/internal/mcpserver"
	"github.com/krkn-chaos/krkn-operator/pkg/files"
	"github.com/krkn-chaos/krkn-operator/pkg/workflows"
)

// CreateWorkflow dispatches POST /api/v1/workflows as the mcpClient. The
// operator validates the DAG, name and categories, and restricts group
// assignment to the mcpClient's own group; a duplicate logical name conflicts.
// The returned workflowId is usable by the existing get/run workflow tools.
func (b *mcpBackend) CreateWorkflow(ctx context.Context, p mcpserver.Principal, req workflows.CreateWorkflowRequest) (workflows.CreateWorkflowResponse, error) {
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, http.MethodPost, WorkflowsPath, nil, req, nil, b.h.CreateWorkflow)
	if err != nil {
		return workflows.CreateWorkflowResponse{}, errMCPInternal()
	}
	if err := backendErrorFromDispatch(res); err != nil {
		if isForeignGroupAssignment(err) {
			return workflows.CreateWorkflowResponse{}, &mcpserver.BackendError{Code: mcpserver.CodeForbidden, Message: "permission denied"}
		}
		return workflows.CreateWorkflowResponse{}, err
	}
	var created workflows.CreateWorkflowResponse
	if err := decodeJSON(res.Body, &created); err != nil {
		return workflows.CreateWorkflowResponse{}, errMCPInternal()
	}
	return created, nil
}

// UpdateWorkflow dispatches PUT /api/v1/workflows/{workflowId} as the
// mcpClient. Ownership (owner-or-admin) is enforced inside updateFileInternal;
// group membership grants read only. Categories semantics follow the operator
// semantics: nil preserves the existing assignment, an explicit empty list clears
// it. Missing and inaccessible workflows are indistinguishable not-founds.
func (b *mcpBackend) UpdateWorkflow(ctx context.Context, p mcpserver.Principal, workflowID string, req workflows.UpdateWorkflowRequest) (workflows.UpdateWorkflowResponse, error) {
	if err := b.checkWorkflowReference(ctx, p, workflowID); err != nil {
		return workflows.UpdateWorkflowResponse{}, err
	}
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, http.MethodPut, WorkflowsPath+"/"+workflowID, nil, req, nil, b.h.UpdateWorkflow)
	if err != nil {
		return workflows.UpdateWorkflowResponse{}, errMCPInternal()
	}
	if err := workflowMutationDispatchError(res); err != nil {
		return workflows.UpdateWorkflowResponse{}, err
	}
	return workflows.UpdateWorkflowResponse{Message: "Workflow updated successfully", WorkflowID: workflowID}, nil
}

// DeleteWorkflow dispatches DELETE /api/v1/workflows/{workflowId} as the
// mcpClient. Deleting the template does not affect existing runs (runs copy
// the graph into KrknGraphRun.Spec at creation; the template is not
// referenced at runtime).
func (b *mcpBackend) DeleteWorkflow(ctx context.Context, p mcpserver.Principal, workflowID string) (workflows.DeleteWorkflowResponse, error) {
	if err := b.checkWorkflowReference(ctx, p, workflowID); err != nil {
		return workflows.DeleteWorkflowResponse{}, err
	}
	res, err := b.h.dispatchAsMCPClient(ctx, p.MCPClientName, http.MethodDelete, WorkflowsPath+"/"+workflowID, nil, nil, nil, b.h.DeleteWorkflow)
	if err != nil {
		return workflows.DeleteWorkflowResponse{}, errMCPInternal()
	}
	if err := workflowMutationDispatchError(res); err != nil {
		return workflows.DeleteWorkflowResponse{}, err
	}
	return workflows.DeleteWorkflowResponse{Message: "Workflow deleted successfully"}, nil
}

// checkWorkflowReference resolves a workflow by ID with mcpClient claims and
// verifies it is a workflow template. Missing, inaccessible and non-workflow
// references fail closed before any mutation is dispatched.
func (b *mcpBackend) checkWorkflowReference(ctx context.Context, p mcpserver.Principal, workflowID string) error {
	fileResp, err := b.h.getFileByIDInternal(withMCPClientClaims(ctx, p.MCPClientName), workflowID)
	if err != nil {
		return errMCPNotFound("workflow %q not found", workflowID)
	}
	if fileResp.FilePurpose != files.FilePurposeWorkflow {
		return errMCPInvalidArg("file %q is not a workflow template", workflowID)
	}
	return nil
}

// isForeignGroupAssignment reports whether a dispatch error is the operator's
// fixed foreign-group assignment denial (rendered as 400 by CreateWorkflow).
func isForeignGroupAssignment(err error) bool {
	var be *mcpserver.BackendError
	return errors.As(err, &be) &&
		be.Code == mcpserver.CodeInvalidArg &&
		strings.Contains(be.Message, "you can only assign files to your own group")
}

// workflowMutationDispatchError maps an update/delete dispatch result. The
// operator renders non-owner mutations as 500 with a fixed ownership message;
// that is an authorization denial and maps to forbidden. All other errors pass
// through unchanged (400 invalid graph/name, 409 duplicate name, 500 internal).
func workflowMutationDispatchError(res dispatchResult) error {
	if res.Status == http.StatusInternalServerError {
		var errResp ErrorResponse
		if json.Unmarshal(res.Body, &errResp) == nil &&
			strings.Contains(errResp.Message, "only the workflow owner or an admin can") {
			return &mcpserver.BackendError{Code: mcpserver.CodeForbidden, Message: "permission denied"}
		}
	}
	err := backendErrorFromDispatch(res)
	if isForeignGroupAssignment(err) {
		return &mcpserver.BackendError{Code: mcpserver.CodeForbidden, Message: "permission denied"}
	}
	return err
}
