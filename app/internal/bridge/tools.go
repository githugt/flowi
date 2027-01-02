// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

// toolServices are the services of the tool pages that stand on their own.
type toolServices struct {
	decoder  *DecoderService
	har      *HARService
	compare  *CompareService
	database *DatabaseService
	webhooks *WebhookService
	security *SecurityService
}

func (a *App) buildTools() {
	a.decoder = &DecoderService{}
	a.har = &HARService{app: a}
	a.compare = &CompareService{app: a}
	a.database = &DatabaseService{app: a}
	a.webhooks = &WebhookService{app: a}
	a.security = &SecurityService{app: a}
}

// Decoder is the service for the page that reads a pasted value.
func (a *App) Decoder() *DecoderService { return a.decoder }

// HAR is the service for the HAR viewer.
func (a *App) HAR() *HARService { return a.har }

// Compare is the service for the Compare page.
func (a *App) Compare() *CompareService { return a.compare }

// Database is the service for the database browser.
func (a *App) Database() *DatabaseService { return a.database }

// Webhooks is the service for sending and receiving webhooks.
func (a *App) Webhooks() *WebhookService { return a.webhooks }

// Security is the service for the security check page.
func (a *App) Security() *SecurityService { return a.security }
