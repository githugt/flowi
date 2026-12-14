// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "github.com/githugt/flowi/lib/serve/cron"

// DescribeCron says a cron expression in words ("Every day at 03:00"), or "" for a pattern it does not know.
// The wording lives in the library, with the cron parser.
func DescribeCron(expr string) string { return cron.Describe(expr) }
