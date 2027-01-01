// The Publish docs dialog's data: what Go says about a collection's documentation site. The rules (which folder is
// refused, how the pages are grouped) are Go's (vm.DocsPlaceOf, vm.DocsRefusal, vm.DocsList); this is only the shapes
// and the choice a dialog opens with.
import type * as bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'

export type DocsAsk = bridge.DocsAskView
export type DocsChoice = bridge.DocsChoiceForm
export type DocsPreview = bridge.DocsPreviewView
export type DocsPublished = bridge.DocsPublishedView

/** What opens the dialog: the collection, and the one kind the opener wants (a notebook's Export menu asks for the notebooks). */
export interface DocsRequest {
  scope: string
  only?: 'notebooks'
}

/** The boxes ticked when the dialog opens. */
export const docsChoiceFor = (only?: 'notebooks'): DocsChoice => ({ requests: only !== 'notebooks', flows: only !== 'notebooks', notebooks: true })
