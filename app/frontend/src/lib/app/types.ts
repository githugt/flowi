// Shapes of the views Go publishes (see internal/bridge).
import type { TypeChoice } from '$lib/request/requesttype'
import type * as bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'
import type * as canvas from '../../../bindings/github.com/githugt/flowi/app/internal/canvas/models.js'
import type * as card from '../../../bindings/github.com/githugt/flowi/app/internal/card/models.js'
import type * as vm from '../../../bindings/github.com/githugt/flowi/app/internal/vm/models.js'
import type * as model from '../../../bindings/github.com/githugt/flowi/lib/model/models.js'
import type * as examplefile from '../../../bindings/github.com/githugt/flowi/lib/examplefile/models.js'

/** A generated view whose listed fields the UI may leave out (Go sends them only when set). */
export type Opt<T, K extends keyof T> = Omit<T, K> & Partial<Pick<T, K>>

export type TreeNode = Omit<Opt<bridge.TreeNode, 'method' | 'type' | 'typeName' | 'where' | 'detail' | 'name' | 'draft' | 'scratch' | 'tree' | 'tags'>, 'children' | 'status'> & { children?: TreeNode[] | null; status?: StatusMark | null }

export type StatusMark = Opt<bridge.StatusMark, 'from' | 'inherited' | 'unknown'>

export type ApprovalView = bridge.ApprovalView
export type LoadView = bridge.LoadView
export type TagChoice = bridge.TagChoice

export type LabelsView = Opt<bridge.LabelsView, 'inherited'>

export type Tree = Omit<bridge.Tree, 'roots'> & { roots: TreeNode[] }

export type Unit = Opt<canvas.Unit, 'parent' | 'concurrent' | 'collapsed' | 'core' | 'cells' | 'above' | 'headW' | 'headH' | 'boxed' | 'down' | 'card' | 'ports'>

export type Edge = Opt<canvas.Edge, 'curve' | 'needs' | 'into' | 'fail' | 'outcome' | 'fromStep' | 'goto' | 'fromPort' | 'down'>

export type Lane = Opt<canvas.Lane, 'port'>

export type GroupBox = Opt<canvas.GroupBox, 'colour' | 'note' | 'parent' | 'folded' | 'foldable'>

export type Diagram = Opt<canvas.Diagram, 'groups'>

export type HookTick = bridge.HookTick

export type FaceRow = card.Row

export type FacePort = Opt<card.Port, 'color' | 'description'>

export type FaceGuard = card.Guard

export type Face = Opt<card.Card, 'verb' | 'guards'>

export type Card = Opt<bridge.Card, 'tip' | 'hooks' | 'face' | 'color' | 'arrowStyle' | 'note' | 'skipped' | 'skipNote' | 'break' | 'paused'>

export type WireField = Opt<bridge.WireField, 'needsName'>
export type WireChoices = Opt<bridge.WireChoices, 'reason'>

export type WireChild = bridge.WireChildView

export type WirePreview = bridge.WirePreviewView

export type Pair = bridge.Pair

export type Choice = Opt<bridge.Choice, 'dep'>

export type Param = Opt<bridge.Param, 'enum' | 'default' | 'complex'>

export type Call = Opt<bridge.Call, 'outcomes' | 'outcomesOwn' | 'ruleKind' | 'inputs' | 'outputs' | 'version' | 'overlay' | 'overlays' | 'open' | 'listen' | 'canListen' | 'over' | 'connections' | 'close' | 'headers' | 'hooks'>

export type LaneForm = Opt<bridge.Lane, 'when'>

export type Use = Opt<bridge.Use, 'type'>

export type DataEdge = bridge.DataEdge

export type ValueRow = bridge.ValueRow

export type StepForm = Opt<bridge.StepForm, 'values' | 'call' | 'variables' | 'varsHeading' | 'intro' | 'cases' | 'branches'>

export type FlowForm = bridge.FlowForm

export type StepChoice = Opt<bridge.StepChoice, 'mode'>

export type IOItem = bridge.IOView

export type SkipProblem = bridge.SkipProblem

export type SkipView = bridge.SkipView

export type DebugView = bridge.DebugView

export type PaletteEntry = bridge.PaletteEntry

export type Slot = Opt<canvas.Slot, 'horizontal' | 'w'>

export type RunView = bridge.RunView

export type SavedRunView = bridge.SavedRunView

export type TimelineBar = bridge.TimelineBar

export type VarUse = bridge.VarUse

export type DataTableView = Opt<bridge.DataTableView, 'sheet'>

export type VarsView = bridge.VarsView

export type PartView = Opt<bridge.PartView, 'lines' | 'rows' | 'code' | 'lang' | 'collapsed'>

export type TestView = Opt<bridge.TestView, 'detail'>

export type NodeData = Opt<bridge.NodeData, 'size' | 'table'>
export interface RunOverview {
  passed: number
  total: number
  median: string
  medianMs: number
  flaky: boolean
}
export interface RunFailing {
  runId: string
  step: string
  name: string
  at: number
  of: number
  reason: string
  change: string
  latest: number
  lastPassed: number
}
export type SavedTimeline = bridge.SavedTimelineView
export type ValueChip = bridge.ValueView

/** One finding of the response check (validate_responses): a status, content type or body the API description does not document. */
export type ConformanceFinding = vm.ConformanceFinding

export interface HistoryRow {
  label: string
  status: string
  /** Go's answer: the run failed, errored or was aborted. */
  failed: boolean
  /** Go's answer: the run neither passed nor failed (cancelled, cut off or still going). */
  unsettled?: boolean
  id: string
  counted?: boolean
  /** Go's sentence for why a run that is not counted is not. */
  uncounted?: string
  // What the Runs tab draws of the run (bridge.HistoryRow): Go words all of it.
  day: string
  clock: string
  took: string
  ms: number
  env: string
  source: string
  who: string
  note: string
  /** The start to the minute ("15:30"), and the run in a line ("15:30: passed in 1.90 s, started by you"): Go words both. */
  short: string
  title: string
  failedStep: string
  at: number
  of: number
  /** How many things the run made and did not remove. */
  owed?: number
}

export type RunComparison = bridge.RunComparisonView

export type DiffView = bridge.DiffView

export type Chip = Opt<bridge.ChipView, 'text' | 'steps'>

export type FlowView = Opt<bridge.FlowView, 'error'>

export type KV = model.KeyValue

export type Extraction = model.Extraction

export type RequestVersion = Opt<model.RequestVersion, 'Name' | 'Expect' | 'Outcomes' | 'Settings' | 'Async' | 'GRPC' | 'Dataset'>

export type ResponseView = Opt<bridge.ResponseView, 'rev' | 'noReply' | 'older' | 'bodyNote' | 'bodyJson' | 'bodyXml' | 'table' | 'contentType' | 'bodyImage' | 'bodyHtml' | 'bodyHex' | 'diagnosis'>

export type DiagnosisFix = vm.Fix

export type DiagnosisField = vm.FieldError

export type Diagnosis = Opt<vm.Diagnosis, 'retryAt'>

export type TableView = bridge.TableView

export type FlowiOverlayInfo = bridge.FlowiOverlayView

export type SpecExport = bridge.SpecExportView

export type FlowiOverlayDiff = bridge.FlowiOverlayDiffView

export type ConnectionInfo = Opt<bridge.ConnectionView, 'target' | 'detail'>

export type GraphQLInfo = vm.GraphQLInfo

export type RequestView = Opt<bridge.RequestView, 'error' | 'linkedWith' | 'jsonrpc' | 'sendPhase' | 'sendError' | 'response' | 'bodyKept' | 'responseKept' | 'async' | 'grpc' | 'dataset' | 'graphql' | 'connection'>

export type Prompt = Opt<bridge.Prompt, 'protocols'>

export type MenuEntry = Opt<bridge.MenuEntry, 'prompt' | 'confirm' | 'confirmTitle' | 'confirmAction' | 'guard' | 'dialog'>

export type MoveTarget = Opt<bridge.MoveTargetView, 'draft'>

export type EnvRow = bridge.EnvRow

export type EnvView = Opt<bridge.EnvView, 'error'>

export type LogLine = bridge.LogLine

export type ProblemIgnore = Opt<bridge.ProblemIgnore, 'host'>

export type ProblemRow = Opt<bridge.ProblemRow, 'node' | 'ignore'>

export type LogSection = bridge.LogSection

/** The log lines added since the window last heard ("panelslog"): from is the window's `logSeq`, to is its next one. */
export interface LogAppend {
  from: number
  to: number
  /** A first section with no title carries on the log's last one. */
  sections: LogSection[]
}

export type Panels = bridge.Panels

export type SettingView = bridge.SettingView

export type SettingsView = bridge.SettingsView

export type SecretUseView = bridge.SecretUseView

export type SecretsView = Opt<bridge.SecretsView, 'error'>

export type ManagerView = Opt<bridge.ManagerView, 'error'>
export type CollectionView = bridge.CollectionView
export type CollectionHealth = bridge.CollectionHealthView

export type ImportView = Opt<bridge.ImportView, 'detected' | 'error' | 'done' | 'notice'>

export type ScheduleView = bridge.ScheduleView

export type ScheduleMark = bridge.RunMarkView

export type ScheduleLast = bridge.LastRunView

export type CronPreview = bridge.CronPreviewView

export type SchedulesView = Opt<bridge.SchedulesView, 'error'>

export type ForwardMode = string // '', pass or save

export interface ForwardTarget { base: string; problem?: string; requests: number }

export interface ForwardPreview { env: string; targets: ForwardTarget[] }

export type ReplayerView = Opt<bridge.ReplayerView, 'error'>

export type TrashView = Opt<bridge.TrashView, 'error'>
export type TrashItem = bridge.TrashItemView

export type AuthPreview = bridge.AuthPreviewView

export type AuthField = Opt<bridge.AuthFieldView, 'label' | 'help' | 'options' | 'default' | 'emptyNote' | 'suggest'>

export type NamedAuth = bridge.NamedAuthView

export type FlowTrialItem = bridge.FlowTrialItemView

export type FlowTrial = bridge.FlowTrialView

export type TokenView = bridge.TokenView
export type AuthStatus = bridge.AuthStatusView

export type AuthsView = bridge.AuthsView

export type BlueprintsView = bridge.BlueprintsView

export type UsedByView = Opt<bridge.UsedByView, 'error'>

export type CookiesView = Opt<bridge.CookiesView, 'error'>

export type AsyncBlock = model.Async

export type AsyncInfo = bridge.AsyncInfo

export type GRPCBlock = model.GRPC

export type GRPCMethod = bridge.GRPCMethodView

export type DatasetBlock = model.Dataset

export type DatasetInfo = bridge.DatasetInfo

export type GRPCInfo = Opt<bridge.GRPCInfo, 'methodsError'>

export type HooksView = bridge.HooksView

/** One row of a Dropdown. */
export interface DropOption {
  value: string
  label: string
  icon?: string // a name known to Icon
  tone?: string // a verb whose colour the label is drawn in
  dot?: boolean // the "configured" dot
  count?: number // how many entries it holds: shown as a badge in place of the dot
  detail?: string
  separator?: boolean
  disabled?: boolean
}

export type ExprHelpView = bridge.ExprHelpView

export type DetailsView = bridge.DetailsView

export type LocationView = bridge.LocationView

export type StoredView = bridge.StoredView

export type MissingVar = bridge.MissingVar

export type MissingView = bridge.MissingView

export type EnvOffer = bridge.EnvOffer

export type SpecOrigin = bridge.SpecOriginView

export type OverlayPreview = bridge.OverlayPreviewView

export type KeptSpec = bridge.KeptSpecView

export type SpecTextField = bridge.SpecTextFieldView

export type SpecText = bridge.SpecTextView

export type SpecUpdate = bridge.SpecUpdateView

export type SpecReview = bridge.SpecReviewView

export type SpecChangeItem = bridge.SpecChangeItemView

export type SpecReach = bridge.SpecReachView

export type SpecSummaryRow = bridge.SpecSummaryRowView

export type StandaloneView = bridge.StandaloneView

export type OperationView = bridge.OperationView

export type CoverageView = bridge.CoverageView

export type BreakageView = bridge.BreakageView

export type SpecChangeView = bridge.SpecChangeView

export type ChecksChoices = bridge.ChecksChoices

export type RequestMatrixChoices = bridge.RequestMatrixChoices

export type MatrixDimView = bridge.MatrixDimView

export type MatrixView = bridge.MatrixView

export type AccessView = bridge.AccessView

export type DriftView = Opt<bridge.DriftView, 'note'>

export type SequenceView = bridge.SequenceView

export type CallView = bridge.CallView
export type CallPart = bridge.CallPart

export type EnvGroup = bridge.EnvGroupView

export type EnvCompareView = Opt<bridge.EnvCompareView, 'error'>

export type ManagedEnv = bridge.ManagedEnvView

export type EnvManageView = bridge.EnvManageView

export type EnvMoveView = bridge.EnvMoveView

export type VariableHint = bridge.VariableHintView

export type SidebarMemory = bridge.SidebarView

export type EnvState = bridge.EnvStateView

export type HoverCardView = Opt<bridge.HoverView, 'verb' | 'where' | 'targetLabel' | 'target' | 'description' | 'moreProblems'>

export type GraphQLSchemaView = bridge.GraphQLSchemaView

export type GQLDirective = Opt<bridge.GQLDirective, 'description'>

export type GQLTypeView = Opt<bridge.GQLTypeView, 'description'>

export type GQLField = Opt<bridge.GQLField, 'description'>

export type GQLArg = Opt<bridge.GQLArg, 'description'>

export type GQLEnumItem = Opt<bridge.GQLEnumItem, 'description'>

export type LiveMessageView = bridge.LiveMessageView

export type LiveView = Opt<bridge.LiveView, 'paused' | 'waiting' | 'unread'>

export type ExampleOutcome = Opt<vm.ExampleOutcome, 'noBody' | 'note'>

export type ExampleKind = vm.ExampleKind

export type ExampleRow = Opt<vm.ExampleRow, 'problem' | 'schema' | 'problems'>

export type SavedRow = Opt<vm.SavedRow, 'drift' | 'problems'>

export type ExamplesList = vm.ExamplesList

/** How a condition tests its field (lib/examplefile): presence, equality, containment, a regular expression, or a JSONPath in a JSON body. */
export type ExampleTest = 'missing' | 'present' | 'equals' | 'contains' | 'regex' | 'jsonpath'

export type ExampleWhen = examplefile.When

export type ExampleDoc = vm.ExampleDoc
export type FuzzResult = vm.FuzzResult
export type FuzzPlan = vm.FuzzPlan
export type FuzzPlace = vm.FuzzPlace
export type FuzzCase = vm.FuzzCase
export type FuzzRunView = bridge.FuzzRunView

export type ExampleEdit = vm.ExampleEdit

export type SchemaRow = Opt<vm.SchemaRow, 'format'>

export type SchemaChange = vm.SchemaChange

export type SchemaProblem = Opt<vm.SchemaProblem, 'saved' | 'name' | 'version' | 'unknown'>

export type ExampleSchema = Opt<vm.SchemaView, 'why'>

export type ExampleTry = vm.ExampleTryView

export type FeedRow = vm.FeedRow

export type ExamplesFeed = vm.FeedView

export type DocumentedPlan = vm.DocumentedPlan

export type NamedConnection = bridge.NamedConnectionView

export type ConnectionScope = bridge.ConnectionScopeView

export type ConnectionsView = bridge.ConnectionsView

export type ConnectionChoice = bridge.ConnectionChoice

export type Destination = bridge.DestinationView

export type DestinationScope = bridge.DestinationScopeView

export type DestinationsView = bridge.DestinationsView

export type DestinationKind = vm.DestinationKind

export type DestinationTest = bridge.DestinationTestView

export type LedgerView = bridge.LedgerView

export type LedgerScope = bridge.LedgerScopeView

export type LedgerRun = bridge.LedgerRunView

export type LedgerEntry = bridge.LedgerEntryView

export type LedgerClean = bridge.LedgerCleanView

export type WorkbenchView = bridge.WorkbenchView

export type WorkbenchChoice = bridge.WorkbenchChoiceView

export type WorkbenchSourceInput = bridge.WorkbenchSourceInput

export type WorkbenchAsk = bridge.WorkbenchAsk

export type WorkbenchAnswer = bridge.WorkbenchAnswer

export type WorkbenchTable = bridge.WorkbenchTableView

export type WorkbenchChart = bridge.WorkbenchChartView

export type WorkbenchJoin = bridge.WorkbenchJoinView

export type WorkbenchCondition = bridge.WorkbenchConditionView

export type WorkbenchShow = bridge.WorkbenchShowView

export type WorkbenchQuestion = bridge.WorkbenchQuestionView

export type WorkbenchBuild = bridge.WorkbenchBuild

export type WorkbenchTables = bridge.WorkbenchTablesView

export type RecorderView = Opt<bridge.RecorderView, 'error' | 'kept'>
export type RecorderForm = bridge.RecorderForm
export type RecRule = bridge.RecRule
export type RecRequest = bridge.RecRequest
export type RecCall = bridge.RecCall
export type RecIgnored = bridge.RecIgnored

export type NotebooksView = bridge.NotebooksView

export type NotebookScope = bridge.NotebookScopeView

export type NotebookInfo = bridge.NotebookInfoView

export type NotebookTarget = bridge.NotebookTargetView

export type NotebookStyle = bridge.NotebookStyleView

export type NotebookPage = bridge.NotebookPageView

export type NotebookBlock = bridge.NotebookBlockView

export type NotebookNeed = bridge.NotebookNeedView

export type NotebookBlockForm = bridge.NotebookBlockForm

export type NotebookResult = bridge.NotebookResultView

export type NotebookRun = bridge.NotebookRunView

export type CaptureView = bridge.CaptureView

export type CaptureMessage = bridge.CaptureMessageView

export type CaptureTarget = bridge.CaptureTargetView

export type CaptureLine = bridge.CaptureLineView

export type CaptureReport = bridge.CaptureReportView

export type CaptureData = bridge.CaptureDataView
