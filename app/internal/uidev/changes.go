// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"context"

	"github.com/githugt/flowi/lib/changes"
	"github.com/githugt/flowi/lib/model"
)

// ReviewChanges answers the Changes screen with made-up differences, so every state of it can be looked at without a
// repository: the shop has a pile of changes (a break, a credential, a schedule, a format-only file), Parcel Service has
// none, "Why it failed" has a file git's conflict markers made unreadable, and everything else is in no repository.
func (b *Backend) ReviewChanges(_ context.Context, collection model.ID) (changes.Report, error) {
	switch collection {
	case "C-demo":
		return madeUpShopChanges(), nil
	case "C-par":
		return changes.Report{Collection: "Parcel Service", Root: "/parcels"}, nil
	case "C-why":
		return madeUpConflict(), nil
	}
	return changes.Report{}, changes.ErrNotRepository
}

func madeUpConflict() changes.Report {
	return changes.Report{Collection: "Why it failed", Root: "/why-failed", Items: []changes.Item{{
		Kind: changes.KindRequest, State: changes.Modified, Name: "limits/too-many", File: "requests/limits/too-many.req.yaml",
		Summary: "The file cannot be read",
		Problem: "It holds git's conflict markers (<<<<<<<) at line 4. Choose a side in an editor, then Flowi can read it again.",
	}}}
}

func madeUpShopChanges() changes.Report {
	const stripe = "variable api_key"
	return changes.Report{Collection: "Demo shop", Root: "/demo", Items: []changes.Item{
		{
			Kind: changes.KindEnvironment, State: changes.Modified, ID: "E-staging", Name: "staging", File: "environments/staging.yaml",
			Summary: "Variable changed, Variable added",
			Changes: []changes.Change{
				{Section: "variables", Label: "Variable changed: base_url", Before: "base_url: https://staging.shop.example", After: "base_url: https://staging2.shop.example"},
				{Section: "variables", Label: "Variable added: api_key", After: "api_key: " + changes.Hidden},
			},
			Impact:  []changes.Impact{{Level: changes.LevelChanges, Text: "Auth, Orders and 3 more read base_url: they use its new value.", Users: []changes.User{{Kind: "request", Name: "orders/create"}}}},
			Secrets: []changes.Finding{{Level: changes.LevelHigh, Where: stripe, Why: "The text looks like a Stripe secret key.", Hint: "Make api_key a secret variable of the environment: its value then stays in your local vault and the file only declares it."}},
		},
		{
			Kind: changes.KindRequest, State: changes.Modified, ID: "R-create", Name: "orders/create", File: "requests/orders/create.req.yaml",
			Summary: "URL changed, Header added, Extraction renamed",
			Changes: []changes.Change{
				{Section: "url", Version: "1", Label: "URL changed", Before: "{{env.base_url}}/orders", After: "{{env.base_url}}/v2/orders"},
				{Section: "headers", Version: "1", Label: "Header added: Idempotency-Key", After: "Idempotency-Key: {{$uuid}}"},
				{Section: "extract", Version: "1", Label: "Extraction renamed: order_id to new_order_id", Before: "order_id = body $.id", After: "new_order_id = body $.id", Detail: "A step that reads order_id finds nothing under that name any more."},
			},
			Impact: []changes.Impact{
				{Level: changes.LevelBreaks, Text: "Breaks flow Checkout, step Pay for an order: version 1 does not extract order_id.", Users: []changes.User{{Kind: "flow", Name: "checkout", ID: "F-checkout"}}},
				{Level: changes.LevelBreaks, Text: "Schedule nightly (0 2 * * *) runs checkout and would start to fail.", Users: []changes.User{{Kind: "schedule", Name: "nightly"}}},
				{Level: changes.LevelChanges, Text: "Changes what 1 flow sends: the URL and the headers."},
				{Level: changes.LevelInfo, Text: "Used by Checkout.", Users: []changes.User{{Kind: "flow", Name: "checkout", Step: "create", ID: "F-checkout"}}},
			},
		},
		{
			Kind: changes.KindRequest, State: changes.Added, ID: "R-refund", Name: "orders/refund", File: "requests/orders/refund.req.yaml",
			Summary: "New request",
			Changes: []changes.Change{{Section: "request", Label: "New request", After: "POST {{env.base_url}}/v2/orders/{{order_id}}/refund"}},
			Impact:  []changes.Impact{{Level: changes.LevelInfo, Text: "No flow runs this request yet."}},
		},
		{
			Kind: changes.KindRequest, State: changes.Modified, ID: "R-health", Name: "health", File: "requests/health.req.yaml",
			Summary: "Only comments or formatting changed", FormatOnly: true,
		},
		{
			Kind: changes.KindFlow, State: changes.Modified, ID: "F-checkout", Name: "checkout", File: "flows/checkout.arazzo.yaml",
			Summary: "Step moved, Step changed",
			Changes: []changes.Change{
				{Section: "steps", Label: "Step moved: wait", Before: "after create", After: "after pay", Detail: "step wait moved from after create to after pay"},
				{Section: "steps", Label: "Step changed: pay (with card)", Before: "tok_visa", After: "tok_mastercard"},
			},
			Impact: []changes.Impact{{Level: changes.LevelChanges, Text: "Schedule nightly (0 2 * * *) runs this flow: its next run uses the changed steps.", Users: []changes.User{{Kind: "schedule", Name: "nightly"}}}},
		},
		{
			Kind: changes.KindFile, State: changes.Modified, Name: "checkout.layout.yaml", File: "flows/checkout.layout.yaml",
			Summary: "Where the steps sit on the canvas",
		},
	}}
}
