package provider

import (
	"errors"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/tuzzmaniandevil/porkbun-go"
)

// addAPIDiagnostics adds a diagnostic with enhanced error information from the
// Porkbun API. Without an API code, keep the original error text so the
// HTTP status and request context survive gateway failures.
//
// This produces more actionable diagnostics than err.Error() alone:
//   - Code: machine-readable identifier (e.g., "INSUFFICIENT_FUNDS")
//   - Message: human-readable description from the API
//   - Hint: suggested remediation when available (e.g., "Add account credit and retry")
func addAPIDiagnostics(diags *diag.Diagnostics, summary string, err error) {
	diags.AddError(summary, apiErrorDetail(err))
}

func apiErrorDetail(err error) string {
	apiErr, ok := errors.AsType[*porkbun.ErrorResponse](err)
	if !ok {
		return err.Error()
	}

	var detail string
	if apiErr.Code != "" {
		detail = fmt.Sprintf("Code: %s\nMessage: %s", apiErr.Code, apiErr.Message)
	} else {
		detail = err.Error()
	}
	if apiErr.NextAction != nil && apiErr.NextAction.Hint != "" {
		detail += fmt.Sprintf("\nSuggested action: %s", apiErr.NextAction.Hint)
	}
	return detail
}
