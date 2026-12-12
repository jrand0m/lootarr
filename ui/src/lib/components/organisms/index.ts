// Copyright (c) 2026 jrand0m. All rights reserved.
// Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
// Copying this code or making clean-room copies of this product is forbidden.

// Organisms barrel: molecules and atoms composed into screen regions. Import from '../organisms'.

// Lane B: overlays.
export { default as Dialog } from './Dialog/Dialog.svelte';
export { default as Drawer } from './Drawer/Drawer.svelte';
export { default as ConfirmDialog } from './ConfirmDialog/ConfirmDialog.svelte';
export { default as AssignDialog } from './AssignDialog/AssignDialog.svelte';
export { default as BulkAssignDialog } from './BulkAssignDialog/BulkAssignDialog.svelte';
export { default as UntrackedDownloads } from './UntrackedDownloads/UntrackedDownloads.svelte';
export { default as Wizard } from './Wizard/Wizard.svelte';
export { default as ToastRegion } from './ToastRegion/ToastRegion.svelte';
export { ToastQueue, type ToastInput, type ToastEntry } from '../../toast/toasts.svelte';
export type { DialogCloseReason } from './Dialog/Dialog.svelte';
export type { ConfirmChoice } from './ConfirmDialog/ConfirmDialog.svelte';
export type { AssignSubmit } from './AssignDialog/AssignDialog.svelte';
export type { WizardStep } from './Wizard/Wizard.svelte';

// Lane B: explanation and decision.
export { default as EvidencePanel } from './EvidencePanel/EvidencePanel.svelte';
export { default as DecisionPanel, overrideLevel, mainReason } from './DecisionPanel/DecisionPanel.svelte';
export { default as ReleaseResults } from './ReleaseResults/ReleaseResults.svelte';
export { default as ReleaseSearchTable } from './ReleaseSearchTable/ReleaseSearchTable.svelte';
export { default as GrabItemDialog } from './GrabItemDialog/GrabItemDialog.svelte';
export { default as ProfileScoreTable } from './ProfileScoreTable/ProfileScoreTable.svelte';
export type { SearchRow, SearchRelease, GrabFocus } from './ReleaseSearchTable/ReleaseSearchTable.svelte';
export type { DialogAnswer } from './GrabItemDialog/GrabItemDialog.svelte';
export type { ProfileScore } from './ProfileScoreTable/ProfileScoreTable.svelte';
export type { Evidence, Threshold, ReasonCategory } from './EvidencePanel/EvidencePanel.svelte';
export type { AutomationOutcome, Decision, DecisionReason, OverrideLevel } from './DecisionPanel/DecisionPanel.svelte';

// Lane B: headers, navigation and picking.
export { default as EntityHeader } from './EntityHeader/EntityHeader.svelte';
export { default as CommandPalette } from './CommandPalette/CommandPalette.svelte';
export { default as VariantPicker } from './VariantPicker/VariantPicker.svelte';
export type { EntityStatus, EntityFact } from './EntityHeader/EntityHeader.svelte';
export type { PaletteItem } from './CommandPalette/CommandPalette.svelte';
export type { Variant } from './VariantPicker/VariantPicker.svelte';

// PlanDiff is heavy for first load: load it on demand, never import it statically into a route.
//   {#await loadPlanDiff() then PlanDiff}<PlanDiff … />{/await}
export const loadPlanDiff = () => import('./PlanDiff/PlanDiff.svelte').then((m) => m.default);
export type { PlanGroup, PlanOp, PlanField, PlanOpKind } from './PlanDiff/PlanDiff.svelte';

// Lane A: data and forms.
export { default as SchemaForm } from './SchemaForm/SchemaForm.svelte';
export { default as PluginSettingsForm } from './PluginSettingsForm/PluginSettingsForm.svelte';
export { default as PluginInstallDialog } from './PluginInstallDialog/PluginInstallDialog.svelte';
export type { ActionReply } from './PluginSettingsForm/PluginSettingsForm.svelte';
export type { ModuleChange } from './PluginInstallDialog/PluginInstallDialog.svelte';
export { default as SetupFlow } from './SetupFlow/SetupFlow.svelte';
export { default as OrderedListEditor } from './OrderedListEditor/OrderedListEditor.svelte';
export { default as ToggleMatrix } from './ToggleMatrix/ToggleMatrix.svelte';
export { default as LiveTestBox } from './LiveTestBox/LiveTestBox.svelte';
export { default as ConditionRow } from './ConditionRow/ConditionRow.svelte';
export { default as FilterBar } from './FilterBar/FilterBar.svelte';
export { default as DataTable } from './DataTable/DataTable.svelte';
export { default as PosterGrid } from './PosterGrid/PosterGrid.svelte';
export { default as Timeline } from './Timeline/Timeline.svelte';
export { default as RuleTable } from './RuleTable/RuleTable.svelte';
export type { SetupDriver, SetupCode, SetupOutcome } from './SetupFlow/SetupFlow.svelte';
export type {
  SettingsSchema, SchemaField, SchemaFieldType, SchemaOption, SchemaGroup, SchemaCondition, SchemaValidation,
  SetupFlowSpec, SetupFlowKind, FieldMeta, FormValues,
} from '../../forms/schema';
export type { OrderedItem } from './OrderedListEditor/OrderedListEditor.svelte';
export type { MatrixColumn, MatrixRow, MatrixValue, MatrixCell } from './ToggleMatrix/ToggleMatrix.svelte';
export type { TestResult, TestField, TestCondition } from './LiveTestBox/LiveTestBox.svelte';
export type { ConditionValue, ConditionKindOption } from './ConditionRow/ConditionRow.svelte';
export type { FilterFacet, FilterOption, FilterState } from '../../filters/url';
export { filterToParams, filterFromParams, emptyFilter } from '../../filters/url';
export type { Column, SortState } from './DataTable/DataTable.svelte';
export type { PosterItem } from './PosterGrid/PosterGrid.svelte';
export type { TimelineEntry, TimelineKind, TimelineStatus } from './Timeline/Timeline.svelte';

// Calendar and LogViewer are heavy for first load: load them on demand, never import them statically.
//   {#await loadCalendar() then Calendar}<Calendar … />{/await}
export const loadCalendar = () => import('./Calendar/Calendar.svelte').then((m) => m.default);
export const loadLogViewer = () => import('./LogViewer/LogViewer.svelte').then((m) => m.default);
export type { CalendarEvent, CalendarView } from './Calendar/Calendar.svelte';
export type { LogLine, LogLevel } from '../../format/log';
export { default as TorrentArchiveTable, archiveFilters } from './TorrentArchiveTable/TorrentArchiveTable.svelte';
export type { ArchiveRow, ArchiveFilter } from './TorrentArchiveTable/TorrentArchiveTable.svelte';
